package resources

import (
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/sheltertechsf/sheltertech-go/internal/addresses"
	"github.com/sheltertechsf/sheltertech-go/internal/categories"
	"github.com/sheltertechsf/sheltertech-go/internal/common"
	"github.com/sheltertechsf/sheltertech-go/internal/db"
	"github.com/sheltertechsf/sheltertech-go/internal/notes"
	"github.com/sheltertechsf/sheltertech-go/internal/phones"
	"github.com/sheltertechsf/sheltertech-go/internal/schedules"
	"github.com/sheltertechsf/sheltertech-go/internal/searchindex"
	"log"
	"net/http"
	"strconv"
)

type Manager struct {
	DbClient    *db.Manager
	SearchIndex searchindex.Indexer
}

func New(dbManager *db.Manager) *Manager {
	return NewWithDependencies(dbManager, searchindex.NoopIndexer{})
}

func NewWithDependencies(dbManager *db.Manager, indexer searchindex.Indexer) *Manager {
	if indexer == nil {
		indexer = searchindex.NoopIndexer{}
	}
	return &Manager{
		DbClient:    dbManager,
		SearchIndex: indexer,
	}
}

// GetByID Get a resource by ID
//
//	@Summary		Get Resource
//	@Description	gets a single service by resource ID
//	@Tags			resources
//	@Accept			json
//	@Produce		json
//	@Success		200	{array}	resources.Resource
//	@Router			/resources/{id} [get]
func (m *Manager) GetByID(w http.ResponseWriter, r *http.Request) {
	resourceId, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		log.Printf("%v", err)
	}
	dbService := m.DbClient.GetResourceById(resourceId)
	response := FromDBType(dbService)
	response.Schedule = schedules.FromDBType(m.DbClient.GetScheduleByResourceId(resourceId))
	response.Categories = categories.FromDBTypeArray(m.DbClient.GetPreloadedCategoriesByResourceID(resourceId))
	response.Notes = notes.FromNoteDBTypeArray(m.DbClient.GetNotesByResourceID(resourceId))
	response.Addresses = addresses.FromAddressesDBTypeArray(m.DbClient.GetAddressesByResourceID(resourceId))
	response.Phones = phones.FromDBTypeArray(m.DbClient.GetPhonesByResourceID(resourceId))
	response.Services = ConvertPreloadedServicesToResourceServices(m.DbClient.GetApprovedServicesByResourceId(resourceId), m.DbClient)

	resourceResponse := &ResourceResponse{
		Resource: response,
	}
	writeJson(w, resourceResponse)
}

func (m *Manager) GetCount(w http.ResponseWriter, r *http.Request) {
	count, err := m.DbClient.GetResourcesCount()
	if err != nil {
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
	}
	w.WriteHeader(http.StatusOK)
	_, err = w.Write([]byte(strconv.Itoa(count)))
	if err != nil {
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
	}
}

// Delete deactivates an approved resource and its approved child services.
//
//	@Summary		Delete Resource
//	@Description	deactivate an approved resource and its approved services
//	@Tags			resources
//	@Param			id	path	integer	true	"Resource ID"
//	@Success		200
//	@Failure		400
//	@Failure		404
//	@Failure		412
//	@Failure		500
//	@Router			/resources/{id} [delete]
func (m *Manager) Delete(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	resourceId, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid resource ID", http.StatusBadRequest)
		return
	}

	status, err := m.DbClient.GetResourceStatusByID(resourceId)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if status == nil {
		http.Error(w, "404: Resource not found for ID: "+idStr, http.StatusNotFound)
		return
	}
	if *status != db.ResourceStatusApproved {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}

	deactivatedServiceIds, err := m.DbClient.DeactivateResourceAndApprovedServices(resourceId)
	if err != nil {
		http.Error(w, "Failed to deactivate resource", http.StatusInternalServerError)
		return
	}

	m.removeDeactivatedObjectsFromSearchIndex(resourceId, deactivatedServiceIds)

	w.WriteHeader(http.StatusOK)
}

func (m *Manager) removeDeactivatedObjectsFromSearchIndex(resourceId int, serviceIds []int) {
	if err := m.SearchIndex.DeleteObject(searchindex.ResourceObjectID(resourceId)); err != nil {
		log.Printf("failed to remove resource %d from search index: %v", resourceId, err)
	}
	for _, serviceId := range serviceIds {
		if err := m.SearchIndex.DeleteObject(searchindex.ServiceObjectID(serviceId)); err != nil {
			log.Printf("failed to remove service %d from search index: %v", serviceId, err)
		}
	}
}

func writeJson(w http.ResponseWriter, object interface{}) {
	writeJsonWithStatus(w, object, http.StatusOK)
}

func (m *Manager) CreateNote(w http.ResponseWriter, r *http.Request) {
	resourceId, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid resource ID format")
		return
	}

	var createReq ResourceNoteCreateRequest
	err = json.NewDecoder(r.Body).Decode(&createReq)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if createReq.Note == nil {
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if m.DbClient.GetResourceById(resourceId) == nil {
		common.WriteErrorJson(w, http.StatusNotFound, "Resource not found")
		return
	}

	dbNote, err := m.DbClient.CreateResourceNote(resourceId, createReq.Note.Note)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}

	if err := searchindex.RebuildResource(r.Context(), m.DbClient.DB, m.SearchIndex, resourceId); err != nil {
		log.Printf("reindex resource %d after creating note: %v", resourceId, err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}
	writeJsonWithStatus(w, createdResourceNoteResponse(dbNote), http.StatusCreated)
}

func writeJsonWithStatus(w http.ResponseWriter, object interface{}, status int) {
	output, err := json.Marshal(object)
	if err != nil {
		fmt.Println("error:", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(output)
	if err != nil {
		panic(err)
	}
}

func (m *Manager) Certify(w http.ResponseWriter, r *http.Request) {
	resourceId, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid resource ID format")
		return
	}

	certified, err := m.DbClient.CertifyResource(resourceId)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}

	if !certified {
		common.WriteErrorJson(w, http.StatusNotFound, "Resource not found")
		return
	}

	if err := searchindex.RebuildResource(r.Context(), m.DbClient.DB, m.SearchIndex, resourceId); err != nil {
		log.Printf("reindex certified resource %d: %v", resourceId, err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}
	w.WriteHeader(http.StatusOK)
}
