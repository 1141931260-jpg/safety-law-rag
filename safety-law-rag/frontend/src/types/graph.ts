export interface GraphNode {
  id: string;
  label: string;
  type: string;
  document_id?: string;
  doc_code?: string;
  degree: number;
  summary?: string;
  source: 'rule' | 'ai';
}

export interface GraphEdge {
  id: string;
  source: string;
  target: string;
  relation: string;
  document_id?: string;
  weight: number;
}

export interface GraphTypeStat {
  type: string;
  count: number;
}

export interface GraphResponse {
  scope: 'all' | 'document';
  document_id?: string;
  mode: 'rule' | 'ai' | 'hybrid';
  nodes: GraphNode[];
  edges: GraphEdge[];
  type_stats: GraphTypeStat[];
  entity_count: number;
  edge_count: number;
  has_ai_graph: boolean;
  updated_at?: string;
}
