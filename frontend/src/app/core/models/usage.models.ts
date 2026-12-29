export type ToolName = 'devin' | 'copilot' | 'bedrock';

export interface ToolSummary {
  quantity: number;
  cost_usd: number;
  events: number;
}

export interface SummaryResponse {
  developer_id: string;
  month: string;
  total_cost_usd: number;
  total_events: number;
  by_tool: Partial<Record<ToolName, ToolSummary>>;
  last_activity: string;
}

export interface EventItem {
  event_id: string;
  tool: ToolName;
  quantity: number;
  cost_usd: number;
  timestamp: string;
}

export interface EventsResponse {
  items: EventItem[];
}
