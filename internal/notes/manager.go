package notes

import (
	"github.com/sheltertechsf/sheltertech-go/internal/common"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/sheltertechsf/sheltertech-go/internal/db"
	"github.com/sheltertechsf/sheltertech-go/internal/searchindex"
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
	return &Manager{
		DbClient:    dbManager,
		SearchIndex: index,
	}
}

// Deletes a notes table row given its id.
//
//	@Summary		Delete Note
//	@Description	delete a note row given its id
//	@Tags			notes
//	@Accept			json
//	@Produce		None
//	@Success		204 No Content
//	@Router			/notes/{id} [delete]
func (m *Manager) Delete(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid note ID", http.StatusBadRequest)
		return
	}

	deleted, err := m.DbClient.DeleteNoteByID(id)
	if err != nil {
		http.Error(w, "Failed to delete note", http.StatusInternalServerError)
		return
	}

	if deleted == nil {
		http.Error(w, "404: Note not found for ID: "+idStr, http.StatusNotFound)
		return
	}

	if deleted.ResourceId.Valid {
		if err := searchindex.RebuildResource(r.Context(), m.DbClient.DB, m.SearchIndex, int(deleted.ResourceId.Int32)); err != nil {
			common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
			return
		}
	}
	if deleted.ServiceId.Valid {
		if err := searchindex.RebuildService(r.Context(), m.DbClient.DB, m.SearchIndex, int(deleted.ServiceId.Int32)); err != nil {
			common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
