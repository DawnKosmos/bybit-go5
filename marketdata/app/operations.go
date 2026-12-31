package app

// WHY: Diese Liste materialisiert mechanisch die Operationstabellen aus
// 03-operationen.md und 09-handoff-contract.md §4. Der Codingagent erfindet
// keine fachlichen Schnittstellen (09 §3 "Schemas"); ein neuer Eintrag ist
// eine Planentscheidung, kein Handler-Detail.
func operationCatalog() []Operation {
	seriesIDs := FieldSpec{Name: "seriesIds", Type: "array", Required: true, MinItems: 1, MaxItems: 20}
	page := []FieldSpec{optInt("limit"), optStr("cursor")}
	budget := FieldSpec{Name: "budget", Type: "object", Required: true}
	rangeReq := FieldSpec{Name: "range", Type: "object", Required: true}
	idem := FieldSpec{Name: "idempotencyKey", Type: "string", Required: true}
	// join flattens FieldSpec and []FieldSpec groups into one field list.
	join := func(groups ...any) []FieldSpec {
		var out []FieldSpec
		for _, g := range groups {
			switch v := g.(type) {
			case FieldSpec:
				out = append(out, v)
			case []FieldSpec:
				out = append(out, v...)
			default:
				panic("operations: unsupported field group type")
			}
		}
		return out
	}

	ops := []Operation{
		{ID: "capabilities_list", Right: "read", Package: "A1", Implemented: true, Request: join(
			optStr("providerId"), optStr("capabilityId"), optStr("market"), optStr("family"), page)},
		{ID: "instruments_list", Right: "read", Package: "A3", Implemented: true, Request: join(
			// WHY optStr providerId + capabilityId optional (Provider-Plan
			// P1/P2): bestehende Clients senden capabilityId; das Dashboard
			// sendet zusätzlich providerId. Beide sind im Registry-Modus
			// zulässig und werden gegeneinander verifiziert.
			reqStr("capabilityId"), optStr("providerId"), reqStr("discoveryVersion"), optStr("search"), page)},
		{ID: "fields_list", Right: "read", Package: "A3", Implemented: true, Request: join(
			reqStr("capabilityId"), optStr("providerId"), optStr("discoveryVersion"), optStr("snapshotId"), optStr("seriesId"), page)},
		{ID: "coverage_get", Right: "read", Implemented: true, Package: "A3", Request: join(
			seriesIDs, rangeReq, reqStr("discoveryVersion"), optStr("snapshotId"))},
		{ID: "catalog_list", Right: "read", Package: "A2", Implemented: true, Request: join(
			optStr("snapshotId"), optStr("objectKind"), optStr("seriesId"), page)},
		{ID: "lineage_get", Right: "read", Package: "A2", Implemented: true, Request: join(
			reqStr("artifactId"), enumField("direction", "parents", "children"), page)},
		{ID: "discovery_refresh", Right: "probe", Package: "A4", Implemented: true, Request: join(
			reqStr("providerId"), budget, idem)},
		{ID: "availability_probe", Right: "probe", Package: "A4", Implemented: true, Request: join(
			reqStr("capabilityId"), reqStr("instrumentId"), reqStr("discoveryVersion"), rangeReq, budget, idem)},
		{ID: "fetch_plan", Right: "plan", Package: "A4", Implemented: true, Request: join(
			// WHY optStr providerId/capabilityId (Provider-Plan §4.5):
			// explizite Bindung für Serien ohne persistierte Bindung;
			// Pläne sind sonst legacy-Bybit für Altbestand.
			seriesIDs, optStr("providerId"), optStr("capabilityId"),
			rangeReq, reqStr("discoveryVersion"), optStr("snapshotId"),
			enumField("mode", "history", "backfill", "live", "revalidate"), budget, optStr("reason"))},
		{ID: "fetch_start", Right: "fetch", Package: "A4", Implemented: true, Request: join(
			reqStr("planId"), reqStr("planHash"), idem)},
		{ID: "jobs_list", Right: "read", Package: "A4", Implemented: true, Request: join(
			optStr("state"), optStr("providerId"), page)},
		{ID: "job_get", Right: "read", Package: "A4", Implemented: true, Request: join(reqStr("jobId"))},
		{ID: "job_pause", Right: "control", Package: "A4", Implemented: true, Request: jobControl()},
		{ID: "job_resume", Right: "control", Package: "A4", Implemented: true, Request: jobControl()},
		{ID: "job_cancel", Right: "control", Package: "A4", Implemented: true, Request: jobControl()},
		{ID: "quality_get", Right: "read", Package: "A5", Implemented: true, Request: analysisBase()},
		{ID: "profile_get", Right: "read", Implemented: true, Package: "A6", Request: analysisBase()},
		{ID: "compare_get", Right: "read", Implemented: true, Package: "A6", Request: join(
			analysisBase(), optStr("comparisonRaster"))},
		{ID: "sample_get", Right: "sample", Package: "A5", Implemented: true, Request: join(
			reqStr("snapshotId"), reqStr("seriesId"), rangeReq,
			FieldSpec{Name: "fieldIds", Type: "array", Required: true, MinItems: 1, MaxItems: 12},
			optInt("count"), optStr("cursor"))},
		{ID: "chart_get", Right: "read", Implemented: true, Package: "A6", Request: join(
			reqStr("snapshotId"), seriesIDs, rangeReq, reqStr("timeAxis"),
			reqStr("raster"), optInt("pointBudget"), optStr("cursor"), optStr("execution"))},
		{ID: "indicator_get", Right: "read", Implemented: true, Package: "A6", Request: join(
			reqStr("snapshotId"), seriesIDs, rangeReq, reqStr("timeAxis"), reqStr("raster"),
			reqStr("indicatorId"), reqInt("indicatorVersion"),
			FieldSpec{Name: "parameters", Type: "object", Required: true},
			optInt("pointBudget"), optStr("execution"))},
		{ID: "curate_preview", Right: "plan", Implemented: true, Package: "A6", Request: join(
			FieldSpec{Name: "snapshotIds", Type: "array", Required: true, MinItems: 1, MaxItems: 20},
			reqObj("recipe"))},
		{ID: "export_preview", Right: "plan", Package: "A5", Implemented: true, Request: join(
			optArr("snapshotIds"), optStr("resultArtifactId"),
			reqStr("profile"), optObj("range"), optArr("fieldIds"), reqObj("recipe"))},
		{ID: "curate_start", Right: "curate", Implemented: true, Package: "A6", Request: join(
			reqStr("planId"), reqStr("planHash"), idem)},
		{ID: "export_start", Right: "export", Package: "A5", Implemented: true, Request: join(
			reqStr("planId"), reqStr("planHash"), idem)},
		{ID: "artifact_get", Right: "read", Package: "A5", Implemented: true, Request: join(reqStr("artifactId"))},
		// WHY these two ops: download-infokarte-plan §6 Phase 1 adds the
		// only read surface the infocard needs beyond existing ops —
		// snapshot list per series and CAS bytes for a finished export.
		{ID: "snapshots_list", Right: "read", Package: "A5", Implemented: true, Request: join(reqStr("seriesId"))},
		{ID: "artifact_download", Right: "read", Package: "A5", Implemented: true, Request: join(reqStr("artifactId"))},
		// WHY infokarte-profilbestand §§1/4: target-bound stock read and
		// the single two-strategy load operation (missing|full).
		{ID: "profile_stock_get", Right: "read", Package: "A5", Implemented: true, Request: join(
			reqStr("seriesId"), reqStr("profile"), rangeReq,
			optStr("providerId"), optStr("capabilityId"), optStr("profileParams"),
			optArr("fieldIds"), optStr("discoveryVersion"))},
		// WHY kein budget-Parameter: Profilladen kennt keine selbst
		// gesetzte Obergrenze; der Worker checkpointet Seiten im
		// Parquet-Katalog, ein Abbruch setzt daran fort (Lernbeispiel
		// docs/round-two/keine-selbstgesetzten-budgets.md).
		{ID: "profile_load", Right: "fetch", Package: "A5", Implemented: true, Request: join(
			reqStr("seriesId"), reqStr("profile"), rangeReq,
			enumField("strategy", "missing", "full"), idem,
			optStr("providerId"), optStr("capabilityId"), optStr("profileParams"),
			optArr("fieldIds"), optStr("discoveryVersion"))},
		{ID: "storage_get", Right: "read", Package: "A2", Implemented: true, Request: join(optStr("objectKind"), page)},
		{ID: "delete_preview", Right: "plan", Implemented: true, Package: "A2", Request: join(
			FieldSpec{Name: "objectIds", Type: "array", Required: true, MinItems: 1, MaxItems: 100},
			reqArr("expectedVersions"))},
		{ID: "delete_confirm", Right: "delete", Implemented: true, Package: "A7", Request: join(
			reqStr("planId"), reqStr("planHash"), reqStr("approvalId"), idem)},
		{ID: "maintenance_get", Right: "diagnose", Implemented: true, Package: "A3", Request: join(
			reqStr("capabilityId"), page)},
		{ID: "audit_list", Right: "diagnose", Implemented: true, Package: "A7", Request: join(
			optStr("actorId"), optStr("operationId"), optObj("range"), page)},
		{ID: "maintenance_report", Right: "report", Implemented: true, Package: "A3", Request: join(
			reqStr("capabilityId"),
			FieldSpec{Name: "evidenceIds", Type: "array", Required: true, MinItems: 1, MaxItems: 20},
			enumField("classification", "provider", "access", "limit", "transient", "gap", "parser", "discovery", "unknown"),
			reqStr("description"), idem)},
		{ID: "recipe_preview", Right: "plan", Implemented: true, Package: "A6", Request: join(
			FieldSpec{Name: "snapshotIds", Type: "array", Required: true, MinItems: 1, MaxItems: 20},
			enumField("analysisOperation", "quality", "profile", "compare", "chart", "indicator"),
			reqObj("parameters"))},
		{ID: "recipe_save", Right: "compute", Implemented: true, Package: "A6", Request: join(
			reqStr("planId"), reqStr("planHash"), optStr("parentRecipeId"),
			reqInt("expectedVersion"), idem)},
		{ID: "recipe_get", Right: "read", Implemented: true, Package: "A6", Request: join(reqStr("recipeId"), reqInt("version"))},
		{ID: "recipe_run", Right: "compute", Implemented: true, Package: "A6", Request: join(
			reqStr("recipeId"), reqInt("version"), budget, idem)},
		{ID: "recipe_result_get", Right: "read", Implemented: true, Package: "A6", Request: join(
			reqStr("artifactId"), optStr("cursor"), optInt("limit"))},
	}
	return ops
}

func jobControl() []FieldSpec {
	return []FieldSpec{
		reqStr("jobId"),
		reqInt("expectedVersion"),
		reqStr("idempotencyKey"),
	}
}

func analysisBase() []FieldSpec {
	return []FieldSpec{
		reqStr("snapshotId"),
		{Name: "seriesIds", Type: "array", Required: true, MinItems: 1, MaxItems: 20},
		{Name: "range", Type: "object", Required: true},
		enumField("timeAxis", "event", "publication", "receipt"),
		{Name: "metricIds", Type: "array", Required: true, MinItems: 1, MaxItems: 20},
		{Name: "fieldIds", Type: "array", MaxItems: 12},
		enumFieldOpt("groupBy", "none", "series", "utcDay"),
		optInt("limit"),
		optStr("cursor"),
		enumFieldOpt("execution", "interactive", "job"),
	}
}

func enumFieldOpt(name string, vals ...string) FieldSpec {
	return FieldSpec{Name: name, Type: "string", Enum: vals}
}

func optArr(name string) FieldSpec { return FieldSpec{Name: name, Type: "array"} }

var _ = optObj
