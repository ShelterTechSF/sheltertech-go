package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/sheltertechsf/sheltertech-go/internal/addresses"
	"github.com/sheltertechsf/sheltertech-go/internal/categories"
	"github.com/sheltertechsf/sheltertech-go/internal/common"
	"github.com/sheltertechsf/sheltertech-go/internal/db"
	"github.com/sheltertechsf/sheltertech-go/internal/documents"
	"github.com/sheltertechsf/sheltertech-go/internal/eligibilities"
	"github.com/sheltertechsf/sheltertech-go/internal/instructions"
	"github.com/sheltertechsf/sheltertech-go/internal/notes"
	"github.com/sheltertechsf/sheltertech-go/internal/phones"
	"github.com/sheltertechsf/sheltertech-go/internal/programs"
	"github.com/sheltertechsf/sheltertech-go/internal/resources"
	"github.com/sheltertechsf/sheltertech-go/internal/schedules"
	"github.com/sheltertechsf/sheltertech-go/internal/searchindex"
	"golang.org/x/text/language"
	"log"
	"mime"
	"net/http"
	"strconv"
)

type Manager struct {
	DbClient         *db.Manager      // ← Same
	TranslateService TranslateService // ← NEW: Injectable service
	PDFService       PDFService       // ← NEW: Injectable service
	GoogleConfig     GoogleConfig     // ← Same
	PDFCrowdConfig   PDFCrowdConfig   // ← Same
	SearchIndex      searchindex.Indexer
}

func New(dbManager *db.Manager, translateCredentials string, pdfCrowdUsername, pdfCrowdApiKey string, indexers ...searchindex.Indexer) *Manager {
	googleConfig := GoogleConfig{
		TranslateCredential: translateCredentials,
	}

	pdfCrowdConfig := PDFCrowdConfig{
		Enabled: pdfCrowdUsername != "" && pdfCrowdApiKey != "",
		User:    pdfCrowdUsername,
		Key:     pdfCrowdApiKey,
	}

	return NewWithDependencies( // ← NEW: Calls other constructor
		dbManager,
		NewGoogleTranslateService(translateCredentials),                              // ← NEW: Creates real service
		NewPDFCrowdService(pdfCrowdConfig.Enabled, pdfCrowdUsername, pdfCrowdApiKey), // ← NEW: Creates real service
		googleConfig,
		pdfCrowdConfig,
		indexers...,
	)
}

func NewWithDependencies(
	dbManager *db.Manager,
	translateService TranslateService, // ← NEW: Accepts interface
	pdfService PDFService, // ← NEW: Accepts interface
	googleConfig GoogleConfig,
	pdfCrowdConfig PDFCrowdConfig,
	indexers ...searchindex.Indexer,
) *Manager {
	return &Manager{
		DbClient:         dbManager,        // ← Same as before
		TranslateService: translateService, // ← NEW: Injected service
		PDFService:       pdfService,       // ← NEW: Injected service
		GoogleConfig:     googleConfig,     // ← Same as before
		PDFCrowdConfig:   pdfCrowdConfig,   // ← Same as before
		SearchIndex:      resolveSearchIndex(indexers),
	}
}

// GetByID Get a service by ID
//
//	@Summary		Get Service
//	@Description	gets a single service by service ID
//	@Tags			services
//	@Accept			json
//	@Produce		json
//	@Success		200	{array}	services.Service
//	@Router			/services/{id} [get]
func (m *Manager) GetByID(w http.ResponseWriter, r *http.Request) {
	// Get the ID from the URL parameters
	serviceId, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid service ID format")
		return
	}

	// Retrieve the service from the database
	dbService, err := m.DbClient.GetServiceById(serviceId)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Failed to retrieve service")
		return
	}

	// Populate the response with service details
	response := FromDBType(dbService)
	response.Categories = categories.FromDBTypeArray(m.DbClient.GetCategoriesByServiceID(serviceId))
	response.Notes = notes.FromNoteDBTypeArray(m.DbClient.GetNotesByServiceID(serviceId))
	response.Addresses = addresses.FromAddressesDBTypeArray(m.DbClient.GetAddressesByServiceID(serviceId))
	response.Eligibilities = eligibilities.FromEligibilitiesDBTypeArray(m.DbClient.GetEligibilitiesByServiceID(serviceId))
	response.Instructions = instructions.FromInstructionDBTypeArray(m.DbClient.GetInstructionsByServiceID(serviceId))
	response.Documents = documents.FromDocumentDBTypeArray(m.DbClient.GetDocumentsByServiceID(serviceId))
	response.Schedule = schedules.FromDBType(m.DbClient.GetScheduleByServiceId(serviceId))

	// Add program if available
	if dbService.ProgramId.Valid {
		response.Program = programs.FromDBProgramType(m.DbClient.GetProgramById(int(dbService.ProgramId.Int32)))
	}

	// Add resource if available
	if dbService.ResourceId.Valid {
		response.Resource = resources.FromDBType(m.DbClient.GetResourceById(int(dbService.ResourceId.Int32)))
	}

	// Populate resource details
	response.Resource.Schedule = schedules.FromDBType(m.DbClient.GetScheduleByResourceId(response.Resource.Id))
	response.Resource.Categories = categories.FromDBTypeArray(m.DbClient.GetCategoriesByResourceID(response.Resource.Id))
	response.Resource.Notes = notes.FromNoteDBTypeArray(m.DbClient.GetNotesByResourceID(response.Resource.Id))
	response.Resource.Addresses = addresses.FromAddressesDBTypeArray(m.DbClient.GetAddressesByResourceID(response.Resource.Id))
	response.Resource.Phones = phones.FromDBTypeArray(m.DbClient.GetPhonesByResourceID(response.Resource.Id))
	response.Resource.Services = resources.ConvertServicesToResourceServices(m.DbClient.GetApprovedServicesByResourceId(response.Resource.Id), m.DbClient)

	// Create and write the response
	serviceResponse := &ServiceResponse{
		Service: response,
	}
	writeJson(w, serviceResponse)
}

// GetCount gets the total number of services.
//
//	@Summary		Get Service Count
//	@Description	gets the total number of services
//	@Tags			services
//	@Produce		json
//	@Success		200	{integer}	integer
//	@Router			/services/count [get]
func (m *Manager) GetCount(w http.ResponseWriter, r *http.Request) {
	count, err := m.DbClient.GetServicesCount()
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, err = w.Write([]byte(strconv.Itoa(count)))
	if err != nil {
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
	}
}

// AddAddress associates an existing address with an existing service.
//
//	@Summary		Add Service Address
//	@Description	associates an existing address with an existing service
//	@Tags			services
//	@Accept			json
//	@Produce		json
//	@Success		200
//	@Success		201
//	@Failure		400	{object}	common.Error
//	@Failure		500	{object}	common.Error
//	@Router			/services/{id}/addresses/{address_id} [put]
func (m *Manager) AddAddress(w http.ResponseWriter, r *http.Request) {
	serviceId, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid service ID format")
		return
	}

	addressId, err := strconv.Atoi(chi.URLParam(r, "address_id"))
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid address ID format")
		return
	}

	created, err := m.DbClient.AddAddressToService(serviceId, addressId)
	if err != nil {
		log.Printf("%v", err)
		if errors.Is(err, db.ErrServiceAddressMissing) {
			common.WriteErrorJson(w, http.StatusBadRequest, "Service or address not found")
			return
		}
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}

	if created {
		if err := searchindex.RebuildService(r.Context(), m.DbClient.DB, m.SearchIndex, serviceId); err != nil {
			common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
			return
		}
		w.WriteHeader(http.StatusCreated)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// ConvertHtmlToPdf method to convert HTML to PDF
//
//	@Summary		Convert HTML to PDF
//	@Description	Converts HTML to PDF, with optional translation
//	@Tags			services
//	@Accept			multipart/form-data
//	@Produce		application/pdf
//	@Param			html			formData	string	true	"HTML content to convert"
//	@Param			target_language	formData	string	false	"Target language for translation"
//	@Success		200	{file}	file	"Generated PDF"
//	@Router			/convert-html-to-pdf [post]
func (m *Manager) ConvertHtmlToPdf(w http.ResponseWriter, r *http.Request) {
	input := HTMLToPDFRequest{}
	if isJSONContentType(r.Header.Get("Content-Type")) {
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			log.Printf("%v", err)
			common.WriteErrorJson(w, http.StatusBadRequest, "Error parsing JSON data")
			return
		}
	} else {
		// Parse form data
		if err := r.ParseForm(); err != nil {
			log.Printf("%v", err)
			common.WriteErrorJson(w, http.StatusBadRequest, "Error parsing form data")
			return
		}

		// Extract HTML and target language from form
		input.HTML = r.FormValue("html")
		input.TargetLanguage = r.FormValue("target_language")
	}

	// Validate input
	if input.HTML == "" {
		common.WriteErrorJson(w, http.StatusBadRequest, "HTML content is required")
		return
	}

	// Process HTML (potentially translate)
	processedHTML, err := m.processHTML(input.HTML, input.TargetLanguage)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, "Failed to process HTML")
		return
	}

	// Convert to PDF using PDFCrowd credentials
	pdfData, err := m.htmlToPDF(processedHTML)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, "Failed to convert HTML to PDF")
		return
	}

	// Set headers for PDF download
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename=translation.pdf")
	w.Write(pdfData)
}

func isJSONContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == "application/json"
}

// processHTML handles potential translation
func (m *Manager) processHTML(html, targetLanguage string) (string, error) {
	// Supported languages
	supportedLanguages := []string{"es", "tl", "zh-TW", "vi", "ar", "ru"}

	// Check if translation is needed
	languageSupported := false
	for _, lang := range supportedLanguages {
		if lang == targetLanguage {
			languageSupported = true
			break
		}
	}

	// Translate if language is supported
	if languageSupported {
		// Check if translation credentials are available
		if m.GoogleConfig.TranslateCredential == "" {
			return "", fmt.Errorf("PDF translation service is not enabled right now. Please contact support or try again later")
		}

		return m.translateHTML(html, targetLanguage)
	}

	return html, nil
}

// translateHTML performs the translation of HTML content
func (m *Manager) translateHTML(html, targetLanguage string) (string, error) {
	// Supported languages map
	supportedLanguages := map[string]bool{
		"en": true, "es": true, "tl": true,
		"zh-TW": true, "vi": true, "ar": true, "ru": true,
	}

	// Validate language
	if !supportedLanguages[targetLanguage] {
		return "", fmt.Errorf("unsupported language: %s", targetLanguage)
	}

	// Check if translation service is available
	if m.TranslateService == nil {
		return "", fmt.Errorf("translation service not available")
	}

	// Parse target language
	target, err := language.Parse(targetLanguage)
	if err != nil {
		return "", fmt.Errorf("invalid language code: %v", err)
	}

	// Use injected translation service
	ctx := context.Background()
	translations, err := m.TranslateService.Translate(ctx, []string{html}, target)
	if err != nil {
		return "", err
	}

	// Return translated text
	if len(translations) > 0 {
		return translations[0], nil
	}

	return "", fmt.Errorf("no translation returned")
}

// htmlToPDF converts HTML to PDF using PDFCrowd credentials
func (m *Manager) htmlToPDF(html string) ([]byte, error) {
	// Check if PDF service is available
	if m.PDFService == nil {
		return nil, fmt.Errorf("PDF service not available")
	}

	// Use injected PDF service
	return m.PDFService.ConvertToPDF(html)
}

func writeJson(w http.ResponseWriter, object interface{}) {
	writeJsonWithStatus(w, object, http.StatusOK)
}

func (m *Manager) DeleteAddress(w http.ResponseWriter, r *http.Request) {
	serviceId, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid service ID format")
		return
	}

	addressId, err := strconv.Atoi(chi.URLParam(r, "address_id"))
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid address ID format")
		return
	}

	status, err := m.DbClient.DeleteServiceAddress(serviceId, addressId)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}

	// Refresh also on an idempotent retry, so a prior index failure can recover.
	if status == db.ServiceAddressDeleteDeleted || status == db.ServiceAddressDeleteNotAssociated {
		if err := searchindex.RebuildService(r.Context(), m.DbClient.DB, m.SearchIndex, serviceId); err != nil {
			common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
			return
		}
	}
	switch status {
	case db.ServiceAddressDeleteDeleted:
		w.WriteHeader(http.StatusNoContent)
	case db.ServiceAddressDeleteNotAssociated:
		w.WriteHeader(http.StatusOK)
	case db.ServiceAddressDeleteMissing:
		common.WriteErrorJson(w, http.StatusBadRequest, "Service or address not found")
	default:
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
	}
}

func resolveSearchIndex(indexers []searchindex.Indexer) searchindex.Indexer {
	if len(indexers) > 0 && indexers[0] != nil {
		return indexers[0]
	}
	return searchindex.NoopIndexer{}
}

// Delete deactivates an approved service.
//
//	@Summary		Delete Service
//	@Description	deactivate an approved service
//	@Tags			services
//	@Param			id	path	integer	true	"Service ID"
//	@Success		200
//	@Failure		400
//	@Failure		404
//	@Failure		412
//	@Failure		500
//	@Router			/services/{id} [delete]
func (m *Manager) Delete(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	serviceId, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid service ID", http.StatusBadRequest)
		return
	}

	status, err := m.DbClient.GetServiceStatusByID(serviceId)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if status == nil {
		http.Error(w, "404: Service not found for ID: "+idStr, http.StatusNotFound)
		return
	}
	if *status != db.ServiceStatusApproved {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}

	err = m.DbClient.DeactivateService(serviceId)
	if err != nil {
		http.Error(w, "Failed to deactivate service", http.StatusInternalServerError)
		return
	}

	if _, disabled := m.SearchIndex.(searchindex.NoopIndexer); !disabled {
		var resourceID sql.NullInt64
		err = m.DbClient.DB.QueryRowContext(r.Context(), "SELECT resource_id FROM public.services WHERE id = $1", serviceId).Scan(&resourceID)
		if err == nil && resourceID.Valid {
			err = searchindex.RebuildResource(r.Context(), m.DbClient.DB, m.SearchIndex, int(resourceID.Int64))
		}
		if err != nil {
			common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
			return
		}
	}
	m.removeDeactivatedServiceFromSearchIndex(serviceId)

	w.WriteHeader(http.StatusOK)
}

func (m *Manager) removeDeactivatedServiceFromSearchIndex(serviceId int) {
	if err := m.SearchIndex.DeleteObject(searchindex.ServiceObjectID(serviceId)); err != nil {
		log.Printf("failed to remove service %d from search index: %v", serviceId, err)
	}
}

type serviceNoteCreateRequest struct {
	Note *serviceNoteCreateParams `json:"note"`
}

type serviceNoteCreateParams struct {
	Note *string `json:"note"`
}

// CreateNote creates a note associated with a service.
func (m *Manager) CreateNote(w http.ResponseWriter, r *http.Request) {
	serviceId, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid service ID format")
		return
	}

	var request serviceNoteCreateRequest
	err = json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if request.Note == nil {
		common.WriteErrorJson(w, http.StatusBadRequest, "Note is required")
		return
	}

	serviceExists, err := m.DbClient.ServiceExistsById(serviceId)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}
	if !serviceExists {
		common.WriteErrorJson(w, http.StatusBadRequest, "Failed to retrieve service")
		return
	}

	dbNote, err := m.DbClient.CreateNoteForService(request.Note.Note, serviceId)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}

	if err := searchindex.RebuildService(r.Context(), m.DbClient.DB, m.SearchIndex, serviceId); err != nil {
		log.Printf("reindex service %d after creating note: %v", serviceId, err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}

	writeJsonWithStatus(w, createdServiceNoteResponse(dbNote), http.StatusCreated)
}

func writeJsonWithStatus(w http.ResponseWriter, object interface{}, status int) {
	output, err := json.Marshal(object)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(output)
	if err != nil {
		panic(err)
	}
}

// Create creates approved services under a resource.
//
//	@Summary		Create Resource Services
//	@Description	creates one or more services under a resource
//	@Tags			services
//	@Accept			json
//	@Produce		json
//	@Param			id		path	integer							true	"Resource ID"
//	@Param			body	body	services.ServicesCreateRequest	true	"Services data"
//	@Success		201		{object}	services.ServicesCreateResponse
//	@Router			/resources/{id}/services [post]
func (m *Manager) Create(w http.ResponseWriter, r *http.Request) {
	resourceId, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid resource ID format")
		return
	}

	var createReq ServicesCreateRequest
	err = json.NewDecoder(r.Body).Decode(&createReq)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if createReq.Services == nil {
		common.WriteErrorJson(w, http.StatusBadRequest, "Services are required")
		return
	}

	dbServices := make([]db.ServiceCreate, 0, len(*createReq.Services))
	for _, service := range *createReq.Services {
		dbServices = append(dbServices, service.ToDBType())
	}

	createdServices, err := m.DbClient.CreateServicesForResource(resourceId, dbServices)
	if err != nil {
		log.Printf("%v", err)
		common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
		return
	}

	if len(createdServices) > 0 {
		if err := m.reindexCreatedServices(r.Context(), resourceId, createdServices); err != nil {
			common.WriteErrorJson(w, http.StatusInternalServerError, common.InternalServerErrorMessage)
			return
		}
	}

	response := &ServicesCreateResponse{
		Services: make([]*CreatedServiceResponse, 0, len(createdServices)),
	}
	for _, createdService := range createdServices {
		response.Services = append(response.Services, &CreatedServiceResponse{
			Service: &CreatedService{Service: m.fromCreatedDBService(createdService)},
		})
	}

	writeJsonWithStatus(w, response, http.StatusCreated)
}

func (m *Manager) fromCreatedDBService(dbService *db.Service) *Service {
	response := FromDBType(dbService)
	response.Categories = categories.FromDBTypeArray(m.DbClient.GetCategoriesByServiceID(dbService.Id))
	response.Notes = notes.FromNoteDBTypeArray(m.DbClient.GetNotesByServiceID(dbService.Id))
	response.Addresses = addresses.FromAddressesDBTypeArray(m.DbClient.GetAddressesByServiceID(dbService.Id))
	response.Eligibilities = eligibilities.FromEligibilitiesDBTypeArray(m.DbClient.GetEligibilitiesByServiceID(dbService.Id))
	response.Instructions = instructions.FromInstructionDBTypeArray(m.DbClient.GetInstructionsByServiceID(dbService.Id))
	response.Documents = documents.FromDocumentDBTypeArray(m.DbClient.GetDocumentsByServiceID(dbService.Id))
	if schedule := m.DbClient.GetScheduleByServiceId(dbService.Id); schedule != nil {
		response.Schedule = schedules.FromDBType(schedule)
	}
	return response
}

func (m *Manager) reindexCreatedServices(ctx context.Context, resourceID int, services []*db.Service) error {
	if err := searchindex.RebuildResource(ctx, m.DbClient.DB, m.SearchIndex, resourceID); err != nil {
		return err
	}
	for _, service := range services {
		if err := searchindex.RebuildService(ctx, m.DbClient.DB, m.SearchIndex, service.Id); err != nil {
			return err
		}
	}
	return nil
}
