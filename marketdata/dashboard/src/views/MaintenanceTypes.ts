export interface MaintenanceReport {
  reportId: string;
  capabilityId: string;
  evidenceIds: string[];
  classification: string;
  description: string;
  createdAt: string;
}
