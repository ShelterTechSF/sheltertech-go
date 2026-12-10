package instructions

import (
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/sheltertechsf/sheltertech-go/internal/db"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstructionUpdateRebuildsPersistedServiceAfterPersistence(t *testing.T) {
	for _, create := range []bool{false} {
		for _, failed := range []bool{false, true} {
			database, mock, err := sqlmock.New()
			require.NoError(t, err)
			method := http.MethodPut
			path := "/instructions/12"
			payload := `{"instruction":{"instruction":"Bring ID"}}`
			if create {
				method = http.MethodPost
				path = "/instructions"
				payload = `{"instruction":{"service_id":33,"instruction":"Bring ID"}}`
				mock.ExpectQuery("INSERT INTO public.instructions").WithArgs(33, "Bring ID").WillReturnRows(sqlmock.NewRows([]string{"id", "instruction", "service_id"}).AddRow(12, "Bring ID", 33))
			} else {
				mock.ExpectQuery("UPDATE public.instructions").WithArgs(12, "Bring ID").WillReturnRows(sqlmock.NewRows([]string{"id", "instruction", "service_id"}).AddRow(12, "Bring ID", 33))
			}
			mock.ExpectQuery("SELECT json_build_object").WithArgs(33).WillReturnRows(sqlmock.NewRows([]string{"json"}).AddRow(`{"service":{"status":1},"instructions":["Bring ID"]}`))
			index := &recordingIndex{}
			if failed {
				index.err = errors.New("index down")
			}
			manager := New(&db.Manager{DB: database}, index)
			router := chi.NewRouter()
			router.Post("/instructions", manager.Create)
			router.Put("/instructions/{id}", manager.Update)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(payload)))
			if failed {
				require.Equal(t, 500, response.Code)
			} else {
				expected := 200
				if create {
					expected = 201
				}
				require.Equal(t, expected, response.Code)
			}
			require.Equal(t, []string{"service_33"}, index.ids)
			require.NoError(t, mock.ExpectationsWereMet())
			database.Close()
		}
	}
}
