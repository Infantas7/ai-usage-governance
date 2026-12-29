package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/seu-usuario/ai-usage-governance/api/internal/service"
)


type DynamoDBRepository struct {
	client *dynamodb.Client
	table  string
}

type dynamoItem struct {
	DeveloperID string  `dynamodbav:"developer_id"`
	SK          string  `dynamodbav:"event_sk"`
	EventID     string  `dynamodbav:"event_id"`
	Tool        string  `dynamodbav:"tool"`
	Quantity    float64 `dynamodbav:"quantity"`
	CostUSD     float64 `dynamodbav:"cost_usd"`
	Timestamp   string  `dynamodbav:"timestamp"`
}

func NewDynamoDBRepository(ctx context.Context, region, endpoint, table string) (*DynamoDBRepository, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
	)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	client := dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
	})

	return &DynamoDBRepository{client: client, table: table}, nil
}

func (r *DynamoDBRepository) Ping(ctx context.Context) error {
	_, err := r.client.DescribeTable(ctx, &dynamodb.DescribeTableInput{
		TableName: aws.String(r.table),
	})
	return err
}

func (r *DynamoDBRepository) PutEvent(ctx context.Context, record service.EventRecord) error {
	item := dynamoItem{
		DeveloperID: record.DeveloperID,
		SK:          record.SK,
		EventID:     record.EventID,
		Tool:        record.Tool,
		Quantity:    record.Quantity,
		CostUSD:     record.CostUSD,
		Timestamp:   record.Timestamp.UTC().Format(time.RFC3339Nano),
	}

	av, err := attributevalue.MarshalMap(item)
	if err != nil {
		return fmt.Errorf("marshal item: %w", err)
	}

	dedupItem, err := attributevalue.MarshalMap(map[string]any{
		"developer_id": "DEDUP#EVENT",
		"event_sk":     "EVENT#" + record.EventID,
		"event_id":     record.EventID,
		"created_at":   time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return fmt.Errorf("marshal dedup item: %w", err)
	}

	_, err = r.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{
		TransactItems: []types.TransactWriteItem{
			{
				Put: &types.Put{
					TableName:           aws.String(r.table),
					Item:                av,
					ConditionExpression: aws.String("attribute_not_exists(event_sk)"),
				},
			},
			{
				Put: &types.Put{
					TableName:           aws.String(r.table),
					Item:                dedupItem,
					ConditionExpression: aws.String("attribute_not_exists(event_sk)"),
				},
			},
		},
	})
	if err != nil {
		if isConditionalCheckCanceled(err) {
			return service.ErrDuplicateEvent
		}
		return fmt.Errorf("transact put event: %w", err)
	}
	return nil
}

func isConditionalCheckCanceled(err error) bool {
	var txErr *types.TransactionCanceledException
	if !errors.As(err, &txErr) {
		return false
	}
	for _, reason := range txErr.CancellationReasons {
		if reason.Code != nil && *reason.Code == "ConditionalCheckFailed" {
			return true
		}
	}
	return false
}


func (r *DynamoDBRepository) ListEventsByDeveloper(ctx context.Context, developerID string, limit int) ([]service.EventRecord, error) {
	out, err := r.client.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(r.table),
		KeyConditionExpression: aws.String("developer_id = :dev"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":dev": &types.AttributeValueMemberS{Value: developerID},
		},
		ScanIndexForward: aws.Bool(false),
		Limit:            aws.Int32(int32(limit)),
	})
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}

	return unmarshalRecords(out.Items)
}

func (r *DynamoDBRepository) ListEventsByDeveloperAndMonth(ctx context.Context, developerID string, month string) ([]service.EventRecord, error) {
	prefix := "TS#" + month
	out, err := r.client.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(r.table),
		KeyConditionExpression: aws.String("developer_id = :dev AND begins_with(event_sk, :prefix)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":dev":    &types.AttributeValueMemberS{Value: developerID},
			":prefix": &types.AttributeValueMemberS{Value: prefix},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("query month summary: %w", err)
	}

	return unmarshalRecords(out.Items)
}

func unmarshalRecords(items []map[string]types.AttributeValue) ([]service.EventRecord, error) {
	records := make([]service.EventRecord, 0, len(items))
	for _, raw := range items {
		var item dynamoItem
		if err := attributevalue.UnmarshalMap(raw, &item); err != nil {
			return nil, fmt.Errorf("unmarshal item: %w", err)
		}
		ts, err := time.Parse(time.RFC3339Nano, item.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("parse timestamp: %w", err)
		}
		records = append(records, service.EventRecord{
			EventID:     item.EventID,
			DeveloperID: item.DeveloperID,
			SK:          item.SK,
			Tool:        item.Tool,
			Quantity:    item.Quantity,
			CostUSD:     item.CostUSD,
			Timestamp:   ts.UTC(),
		})
	}
	return records, nil
}
