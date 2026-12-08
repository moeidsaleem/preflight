// The ten required sections of the docs site (spec addendum) and the pages each must have.
export const SECTIONS = {
  '1 Overview': ['overview', 'tour'],
  '2 Requirements': ['traceability'],
  '3 User guides': ['guides/requester', 'guides/line-manager', 'guides/it-approver', 'guides/coo', 'guides/finance', 'guides/admin', 'guides/auditor'],
  '4 Architecture': ['architecture', 'architecture/system', 'architecture/state-machine', 'architecture/approval-engine', 'architecture/events', 'architecture/data-model', 'architecture/security', 'architecture/idempotency', 'architecture/observability'],
  '5 API and MCP': ['api-reference', 'events-reference', 'mcp'],
  '6 AI': ['ai'],
  '7 Operations': ['operations', 'runbook'],
  '8 Testing': ['testing'],
  '9 Decisions and notes': ['adr', 'assumptions', 'open-questions', 'note', 'changelog'],
  '10 Demo guide': ['demo', 'demo-users'],
};
