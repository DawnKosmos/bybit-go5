package app

import "github.com/DawnKosmos/bybit-go5/marketdata/domain"

// A7 dispatch cases (coverage/maintenance/audit/delete) split from
// service.go to keep the 300-line file limit.

func (s *Service) dispatchA7(env Envelope, reqID string, op Operation, actor Actor, params map[string]any) (bool, Envelope, *domain.AppError) {
	switch op.ID {
	case "coverage_get":
		res, aerr := s.handleCoverage(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "maintenance_get":
		res, aerr := s.handleMaintenanceGet(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "maintenance_report":
		res, aerr := s.handleMaintenanceReport(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "audit_list":
		res, aerr := s.handleAuditList(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "delete_preview":
		res, aerr := s.handleDeletePreview(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "delete_confirm":
		res, aerr := s.handleDeleteConfirm(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "export_preview":
		res, aerr := s.handleExportPreview(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "export_start":
		res, aerr := s.handleExportStart(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "snapshots_list":
		res, aerr := s.handleSnapshotsList(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "artifact_download":
		res, aerr := s.handleArtifactDownload(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "fetch_plan":
		res, aerr := s.handleFetchPlan(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "fetch_start":
		res, aerr := s.handleFetchStart(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "jobs_list":
		res, aerr := s.handleJobsList(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "job_get":
		res, aerr := s.handleJobGet(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "job_pause", "job_resume", "job_cancel":
		res, aerr := s.handleJobControl(actor, op, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "discovery_refresh", "availability_probe":
		res, aerr := s.handleProbeStart(actor, op, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "capabilities_list":
		// WHY Inventar-Modus bei gesetzter Registry (09-Vertrag, Plan
		// §7.2): Dashboard und Clients lesen Capability-Zeilen
		// (providerId/capabilityId/status/accessStatus); die
		// Operationsliste bleibt interne Dispatch-/Rechtewahrheit und
		// wird nur ohne Registry (Bestand/Tests) geliefert.
		if s.Providers != nil {
			env.Result = InventoryResult{Items: s.Providers.Inventory(
				paramString(params, "providerId"),
				paramString(params, "capabilityId"),
				paramString(params, "family"),
			)}
		} else {
			env.Result = s.capabilities(actor)
		}
		return true, env, nil
	case "instruments_list", "fields_list":
		res, aerr := s.handleProvider(op, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "catalog_list", "artifact_get", "storage_get", "lineage_get":
		res, aerr := s.handleCatalog(op, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "profile_stock_get":
		res, aerr := s.handleProfileStockGet(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	case "profile_load":
		res, aerr := s.handleProfileLoad(actor, params)
		if aerr != nil {
			return true, env, withReqID(aerr, reqID)
		}
		env.Result = res
		return true, env, nil
	}
	return false, env, nil
}
