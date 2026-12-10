package services

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/sheltertechsf/sheltertech-go/internal/db"
	"github.com/stretchr/testify/require"
)

func TestAddressRemovalRebuildsServiceAndRepairsIdempotentRetries(t *testing.T) {
	for _, removed := range []bool{false, true} {
		for _, failed := range []bool{false, true} {
			database, mock, err := sqlmock.New()
			require.NoError(t, err)
			mock.ExpectQuery("SELECT.*EXISTS").WithArgs(1, 2).
				WillReturnRows(sqlmock.NewRows([]string{"service", "address"}).AddRow(true, true))
			var count int64
			if removed {
				count = 1
			}
			mock.ExpectExec("DELETE FROM public.addresses_services").WithArgs(1, 2).
				WillReturnResult(sqlmock.NewResult(0, count))
			mock.ExpectQuery("SELECT json_build_object").WithArgs(1).
				WillReturnRows(sqlmock.NewRows([]string{"json"}).AddRow(`{"service":{"status":1},"resource_addresses":[{"latitude":37.7,"longitude":-122.4}]}`))
			index := &noteIndex{}
			if failed {
				index.err = errors.New("index unavailable")
			}
			manager := NewWithDependencies(&db.Manager{DB: database}, nil, nil, GoogleConfig{}, PDFCrowdConfig{}, index)
			router := chi.NewRouter()
			router.Delete("/services/{id}/addresses/{address_id}", manager.DeleteAddress)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest("DELETE", "/services/1/addresses/2", nil))
			status := 200
			if removed {
				status = 204
			}
			if failed {
				status = 500
			}
			require.Equal(t, status, response.Code)
			require.Equal(t, "service_1", index.id)
			if !failed {
				require.Equal(t, map[string]float64{"lat": 37.7, "lng": -122.4}, index.record.(map[string]interface{})["_geoloc"])
			}
			require.NoError(t, mock.ExpectationsWereMet())
			database.Close()
		}
	}
}
