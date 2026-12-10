package phones

import (
	"github.com/sheltertechsf/sheltertech-go/internal/common"
	"net/http"
	"strconv"

	"github.com/sheltertechsf/sheltertech-go/internal/db"
	"github.com/sheltertechsf/sheltertech-go/internal/searchindex"

	"github.com/go-chi/chi/v5"
)

type Manager struct {
	DbClient    *db.Manager
	SearchIndex searchindex.Indexer
}

func New(dbManager *db.Manager, indexers ...searchindex.Indexer) *Manager {
	var index searchindex.Indexer = searchindex.NoopIndexer{}
	if len(indexers) > 0 && indexers[0] != nil {
		index = indexers[0]
	}
	manager := &Manager{
		DbClient:    dbManager,
		SearchIndex: index,
	}
	return manager
}

// Deletes a phones table row given its id
//
//	@Summary		Delete Phones
//	@Description	delete a phones row given its id
//	@Tags			phones
//	@Accept			json
//	@Produce		None
//	@Success		204 No Content
//	@Router			/phones [delete]
func (m *Manager) Delete(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid phone ID", http.StatusBadRequest)
		return
	}

	phone, err := m.DbClient.GetPhoneByID(id)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if phone == nil {
		http.Error(w, "404: Phone not found for ID: "+idStr, http.StatusNotFound)
		return
	}

	err = m.DbClient.DeletePhoneByID(id)
	if err != nil {
		http.Error(w, "Failed to delete phone", http.StatusInternalServerError)
		return
	}

	if phone.ResourceId != 0 {
		if err := searchindex.RebuildResourceAndServices(r.Context(), m.DbClient.DB, m.SearchIndex, phone.ResourceId); err != nil {
			common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
