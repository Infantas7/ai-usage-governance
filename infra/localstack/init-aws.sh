#!/bin/sh
set -eu

awslocal dynamodb create-table \
  --table-name ai_usage_events \
  --attribute-definitions \
    AttributeName=developer_id,AttributeType=S \
    AttributeName=event_sk,AttributeType=S \
  --key-schema \
    AttributeName=developer_id,KeyType=HASH \
    AttributeName=event_sk,KeyType=RANGE \
  --billing-mode PAY_PER_REQUEST
