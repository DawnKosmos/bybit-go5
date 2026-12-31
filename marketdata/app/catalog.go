package app

import "github.com/DawnKosmos/bybit-go5/marketdata/domain"

// CatalogPort is the read port for catalog operations (A2).
// WHY port at the consumer: storage stays replaceable (SQLite now, another
// catalog later) without touching operation contracts (01 port rule).
type CatalogPort interface {
	ListObjects() ([]ObjectInfo, error)
	GetObject(hash string) (ObjectInfo, bool, error)
	StorageBytes() (logical int64, objects int, err error)
	ParentsOf(child string) ([]string, error)
	ChildrenOf(parent string) ([]string, error)
}

type ObjectInfo struct {
	Hash  string `json:"hash"`
	Bytes int64  `json:"bytes"`
	Kind  string `json:"kind"`
}

type CatalogListResult struct {
	Items []ObjectInfo `json:"items"`
}

type ArtifactResult struct {
	ObjectInfo
	ArtifactID string `json:"artifactId"`
}

type StorageResult struct {
	LogicalBytes int64 `json:"logicalBytes"`
	Objects      int   `json:"objects"`
	ReserveBytes int64 `json:"reserveBytes"`
}

type LineageResult struct {
	ObjectID  string   `json:"objectId"`
	Direction string   `json:"direction"`
	Items     []string `json:"items"`
}

// handleCatalog implements catalog_list, artifact_get, storage_get and
// lineage_get behind the same schema/rights gate as every operation.
// A nil Catalog fails closed as UNAVAILABLE (no silent empty success).
func (s *Service) handleCatalog(op Operation, params map[string]any) (any, *domain.AppError) {
	if s.Catalog == nil {
		return nil, domain.Unavailable(op.ID + " (no catalog configured)")
	}
	switch op.ID {
	case "catalog_list":
		objs, err := s.Catalog.ListObjects()
		if err != nil {
			return nil, catalogErr(err)
		}
		kind, _ := params["objectKind"].(string)
		items := make([]ObjectInfo, 0, len(objs))
		for _, o := range objs {
			if kind == "" || o.Kind == kind {
				items = append(items, o)
			}
		}
		return CatalogListResult{Items: items}, nil
	case "artifact_get":
		id, _ := params["artifactId"].(string)
		o, found, err := s.Catalog.GetObject(id)
		if err != nil {
			return nil, catalogErr(err)
		}
		if !found {
			return nil, &domain.AppError{Code: domain.ErrNotFound, Message: "artifact not found: " + id}
		}
		return ArtifactResult{ObjectInfo: o, ArtifactID: id}, nil
	case "storage_get":
		logical, n, err := s.Catalog.StorageBytes()
		if err != nil {
			return nil, catalogErr(err)
		}
		return StorageResult{LogicalBytes: logical, Objects: n, ReserveBytes: reserveBytes()}, nil
	case "lineage_get":
		id, _ := params["artifactId"].(string)
		dir, _ := params["direction"].(string)
		var items []string
		var err error
		if dir == "parents" {
			items, err = s.Catalog.ParentsOf(id)
		} else {
			items, err = s.Catalog.ChildrenOf(id)
		}
		if err != nil {
			return nil, catalogErr(err)
		}
		return LineageResult{ObjectID: id, Direction: dir, Items: items}, nil
	}
	return nil, domain.Unavailable(op.ID)
}

func catalogErr(err error) *domain.AppError {
	return &domain.AppError{Code: domain.ErrStorageBlocked, Message: "catalog unavailable: " + err.Error(), Retryable: true}
}

// reserveBytes is the A2 placeholder for the configured reserve
// max(5 GiB, 10% volume) of 01; volume probing lands with the operator
// wiring in cmd (A2 recovery/backup), never guessed here.
func reserveBytes() int64 { return 5 << 30 }
