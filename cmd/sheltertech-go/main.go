package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/sheltertechsf/sheltertech-go/docs"
	"github.com/sheltertechsf/sheltertech-go/internal/auth"
	"github.com/sheltertechsf/sheltertech-go/internal/bookmarks"
	"github.com/sheltertechsf/sheltertech-go/internal/categories"
	"github.com/sheltertechsf/sheltertech-go/internal/changerequest"
	"github.com/sheltertechsf/sheltertech-go/internal/datathon"
	"github.com/sheltertechsf/sheltertech-go/internal/db"
	"github.com/sheltertechsf/sheltertech-go/internal/eligibilities"
	"github.com/sheltertechsf/sheltertech-go/internal/folders"
	"github.com/sheltertechsf/sheltertech-go/internal/instructions"
	newsarticles "github.com/sheltertechsf/sheltertech-go/internal/news_articles"
	"github.com/sheltertechsf/sheltertech-go/internal/notes"
	"github.com/sheltertechsf/sheltertech-go/internal/phones"
	"github.com/sheltertechsf/sheltertech-go/internal/resources"
	"github.com/sheltertechsf/sheltertech-go/internal/savedsearches"
	"github.com/sheltertechsf/sheltertech-go/internal/searchindex"
	"github.com/sheltertechsf/sheltertech-go/internal/services"
	"github.com/sheltertechsf/sheltertech-go/internal/textings"
	"github.com/sheltertechsf/sheltertech-go/internal/translation"
	"github.com/sheltertechsf/sheltertech-go/internal/users"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/viper"
	httpSwagger "github.com/swaggo/http-swagger"
)

//	@title			Swagger Example API
//	@version		1.0
//	@description	This is a sample server celler server.
//	@termsOfService	http://swagger.io/terms/

//	@contact.name	API Support
//	@contact.url	http://www.swagger.io/support
//	@contact.email	support@swagger.io

//	@license.name	Apache 2.0
//	@license.url	http://www.apache.org/licenses/LICENSE-2.0.html

//	@host		localhost:8080
//	@BasePath	/api/v1

//	@securityDefinitions.basic	BasicAuth

// @externalDocs.description	OpenAPI
// @externalDocs.url			https://swagger.io/resources/open-api/
func main() {

	viper.AutomaticEnv()
	dbUser := viper.GetString("DB_USER")
	dbHost := viper.GetString("DB_HOST")
	dbPort := viper.GetString("DB_PORT")
	dbName := viper.GetString("DB_NAME")
	dbPass := viper.GetString("DB_PASS")
	auth0Domain := viper.GetString("AUTH0_DOMAIN")
	enableJwtVerification := viper.GetBool("ENABLE_JWT_VERIFICATION")
	googleTranslateCredentials := viper.GetString("TRANSLATE_CREDENTIALS")
	pdfCrowdUsername := viper.GetString("PDF_CROWD_USERNAME")
	pdfCrowdApiKey := viper.GetString("PDF_CROWD_API_KEY")
	textellentURL := viper.GetString("TEXTELLENT_URL")
	textellentAPIKey := viper.GetString("TEXTELLENT_API_KEY")
	algoliaAppID := viper.GetString("ALGOLIA_APPLICATION_ID")
	algoliaAPIKey := viper.GetString("ALGOLIA_API_KEY")
	algoliaIndexPrefix := viper.GetString("ALGOLIA_INDEX_PREFIX")
	var jwtKeyfunc keyfunc.Keyfunc
	if auth0Domain != "" {
		jwksUrl := "https://" + auth0Domain + "/.well-known/jwks.json"
		var err error
		jwtKeyfunc, err = keyfunc.NewDefault([]string{jwksUrl})
		if err != nil {
			log.Fatalf("Failed to create keyfunc for %q.\nError: %s", jwksUrl, err)
		}
	}

	dbManager := db.New(dbHost, dbPort, dbName, dbUser, dbPass)
	categoriesManager := categories.New(dbManager)
	changeRequestManager := changerequest.New(dbManager, searchindex.NewAlgoliaIndexer(algoliaAppID, algoliaAPIKey, algoliaIndexPrefix))
	foldersManager := folders.New(dbManager)
	servicesManager := services.New(
		dbManager,
		googleTranslateCredentials,
		pdfCrowdUsername,
		pdfCrowdApiKey,
		searchindex.NewAlgoliaIndexer(algoliaAppID, algoliaAPIKey, algoliaIndexPrefix),
	)
	resourcesManager := resources.NewWithDependencies(
		dbManager,
		searchindex.NewAlgoliaIndexer(algoliaAppID, algoliaAPIKey, algoliaIndexPrefix),
	)
	usersManager := users.New(dbManager)
	bookmarksManager := bookmarks.New(dbManager)
	savedSearchesManager := savedsearches.New(dbManager)
	datathonManager := datathon.New(dbManager)
	newsArticlesManager := newsarticles.New(dbManager)
	eligibilityManager := eligibilities.New(dbManager)
	phonesManager := phones.New(dbManager, searchindex.NewAlgoliaIndexer(algoliaAppID, algoliaAPIKey, algoliaIndexPrefix))
	textingsManager := textings.New(dbManager, textellentURL, textellentAPIKey)
	translationManager := translation.New(services.NewGoogleTranslateService(googleTranslateCredentials), googleTranslateCredentials)
	instructionsManager := instructions.New(dbManager, searchindex.NewAlgoliaIndexer(algoliaAppID, algoliaAPIKey, algoliaIndexPrefix))
	notesManager := notes.New(dbManager, searchindex.NewAlgoliaIndexer(algoliaAppID, algoliaAPIKey, algoliaIndexPrefix))

	if err := sentry.Init(sentry.ClientOptions{
		Dsn:           "https://33395501c62bebff33ef58295a800bb3@o191099.ingest.sentry.io/4505843152846848",
		EnableTracing: true,
		// Set TracesSampleRate to 1.0 to capture 100%
		// of transactions for performance monitoring.
		// We recommend adjusting this value in production,
		TracesSampleRate: 1.0,
	}); err != nil {
		fmt.Printf("Sentry initialization failed: %v", err)
	}

	sentryHandler := sentryhttp.New(sentryhttp.Options{})
	docs.SwaggerInfo.Title = "Swagger Example API"
	docs.SwaggerInfo.Description = "This is a sample server Petstore server."
	docs.SwaggerInfo.Version = "1.0"
	docs.SwaggerInfo.Host = "petstore.swagger.io"
	docs.SwaggerInfo.BasePath = "/v2"
	docs.SwaggerInfo.Schemes = []string{"http", "https"}

	r := chi.NewRouter()
	r.Use(prometheusMiddleware)
	r.Use(middleware.Logger)
	r.Use(sentryHandler.Handle)

	// The frontend calls this endpoint to find out whether there is a logged-in user, including from
	// pages that render fine without one, so it must not be guarded: WithOptionalUser resolves the
	// user into the request context when it can and lets the request through either way. The handler
	// reads it with auth.UserFromContext and reports the unauthenticated case itself.
	r.Group(func(r chi.Router) {
		r.Use(auth.WithOptionalUser(jwtKeyfunc, dbManager))

		r.Get("/api/users/current", usersManager.GetCurrent)
	})

	// Account creation is authenticated but has no DB user yet, so it only requires a validated token
	// identity, which the handler reads with auth.IdentityFromContext.
	r.Group(func(r chi.Router) {
		// This route used to live in the ENABLE_JWT_VERIFICATION group below, and EnsureValidToken is
		// the only thing that checks the issuer and AUTH0_AUDIENCE: RequireIdentity verifies the JWKS
		// signature but accepts a token the tenant minted for any audience. Keep both so the route
		// enforces exactly what it enforced before, until the audience check moves into the
		// request-context middleware and this can go.
		if enableJwtVerification {
			r.Use(auth.EnsureValidToken())
		}
		r.Use(auth.RequireIdentity(jwtKeyfunc))

		r.Post("/api/users", usersManager.SaveUser)
	})

	// TODO: migrate these routes onto the request-context auth above, one domain at a time. Today they
	// are gated only by ENABLE_JWT_VERIFICATION, which is unset in dev and CI, and their handlers take
	// the owner from a user_id query param rather than from the authenticated user, so any caller can
	// read and modify another user's data. Migrating a domain means reading auth.UserFromContext,
	// failing closed when it returns an error, and scoping every query to that user. That handler
	// check is the enforcement, so auth.WithOptionalUser may well be the only middleware needed; add a
	// rejecting variant only if we want these routes to report why a token was refused instead of
	// treating every bad token as logged out. Migrating also needs locally-signed test tokens so the
	// integration tests can authenticate (see the skipped tests in bookmarks_integration_test.go).
	r.Group(func(r chi.Router) {
		if enableJwtVerification {
			r.Use(auth.EnsureValidToken())
		}
		r.Get("/api/folders", foldersManager.Get)
		r.Post("/api/folders", foldersManager.Post)
		r.Get("/api/folders/{id}", foldersManager.GetByID)
		r.Put("/api/folders/{id}", foldersManager.Put)
		r.Delete("/api/folders/{id}", foldersManager.Delete)

		r.Get("/api/bookmarks", bookmarksManager.Get)
		r.Get("/api/bookmarks/{id}", bookmarksManager.GetByID)
		r.Post("/api/bookmarks", bookmarksManager.Submit)
		r.Put("/api/bookmarks/{id}", bookmarksManager.Update)
		r.Delete("/api/bookmarks/{id}", bookmarksManager.DeleteByID)

		r.Get("/api/saved_searches", savedSearchesManager.Get)
		r.Post("/api/saved_searches", savedSearchesManager.Post)
		r.Get("/api/saved_searches/{id}", savedSearchesManager.GetByID)
		// r.Put("/api/saved_searches/{id}", savedSearchesManager.Put)
		r.Delete("/api/saved_searches/{id}", savedSearchesManager.Delete)
	})

	r.Group(func(r chi.Router) {
		r.Mount("/api/swagger", httpSwagger.WrapHandler)
		r.Get("/api/categories", categoriesManager.Get)
		r.Get("/api/categories/{id}", categoriesManager.GetByID)
		r.Get("/api/categories/subcategories/{id}", categoriesManager.GetSubCategoriesByID)
		r.Get("/api/categories/featured", categoriesManager.GetByFeatured)
		r.Get("/api/categories/counts", categoriesManager.GetCategoryCounts)

		r.Get("/api/services/count", servicesManager.GetCount)
		r.Get("/api/services/{id}", servicesManager.GetByID)
		r.Post("/api/services/{id}/notes", servicesManager.CreateNote)
		r.Delete("/api/services/{id}", servicesManager.Delete)
		r.Delete("/api/services/{id}/addresses/{address_id}", servicesManager.DeleteAddress)
		r.Put("/api/services/{id}/addresses/{address_id}", servicesManager.AddAddress)
		r.Post("/api/services/html_to_pdf", servicesManager.ConvertHtmlToPdf)

		r.Get("/api/resources/{id}", resourcesManager.GetByID)
		r.Post("/api/resources/{id}/services", servicesManager.Create)
		r.Post("/api/resources/{id}/notes", resourcesManager.CreateNote)
		r.Get("/api/resources/count", resourcesManager.GetCount)
		r.Post("/api/resources/{id}/certify", resourcesManager.Certify)
		r.Delete("/api/resources/{id}", resourcesManager.Delete)
		r.Get("/api/datathon/content_curation_dataset", datathonManager.GetContentCurationDataset)
		r.Get("/api/datathon/datathon_dataset", datathonManager.GetDatathonDataset)
		r.Get("/metrics", promhttp.Handler().ServeHTTP)

		newsArticlesManager.RegisterRoutes(r)
		r.Get("/api/eligibilities", eligibilityManager.Get)
		r.Get("/api/eligibilities/{id}", eligibilityManager.GetEligibilityById)
		r.Put("/api/eligibilities/{id}", eligibilityManager.UpdateEligibilityById)
		r.Get("/api/eligibilities/featured", eligibilityManager.GetFeaturedEligibilities)
		r.Get("/api/eligibilities/subeligibilities", eligibilityManager.GetSubEligibilities)

		r.Delete("/api/phones/{id}", phonesManager.Delete)
		r.Post("/api/textings", textingsManager.Create)
		r.Post("/api/addresses/{id}/change_requests", changeRequestManager.UpdateAddress)
		r.Post("/api/phones/{id}/change_requests", changeRequestManager.UpdatePhone)
		r.Post("/api/notes/{id}/change_requests", changeRequestManager.UpdateNote)
		r.Post("/api/resources/{id}/change_requests", changeRequestManager.UpdateResource)
		r.Post("/api/schedule_days/{id}/change_requests", changeRequestManager.UpdateScheduleDay)
		r.Post("/api/services/{id}/change_requests", changeRequestManager.UpdateService)
		r.Post("/api/change_requests", changeRequestManager.Create)
		r.Post("/api/translation/translate_text", translationManager.TranslateText)
		r.Post("/api/instructions", instructionsManager.Create)
		r.Put("/api/instructions/{id}", instructionsManager.Update)
		r.Delete("/api/notes/{id}", notesManager.Delete)
	})

	http.ListenAndServe(":3001", r)
}

func setIntegrationTestEnv() {
	// Only set defaults if environment variables are not already set
	if !viper.IsSet("DB_USER") {
		viper.SetDefault("DB_USER", "postgres")
	}
	if !viper.IsSet("DB_HOST") {
		viper.SetDefault("DB_HOST", "localhost")
	}
	if !viper.IsSet("DB_PORT") {
		viper.SetDefault("DB_PORT", "5432")
	}
	if !viper.IsSet("DB_NAME") {
		viper.SetDefault("DB_NAME", "askdarcel_development")
	}
	if !viper.IsSet("DB_PASS") {
		viper.SetDefault("DB_PASS", "")
	}
	if !viper.IsSet("AUTH0_DOMAIN") {
		viper.SetDefault("AUTH0_DOMAIN", "login.sfserviceguide.org")
	}
}
