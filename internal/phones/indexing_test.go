package phones

import (
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi/v5"
	"github.com/sheltertechsf/sheltertech-go/internal/db"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

type recordingIndex struct {
	ids     []string
	records []interface{}
	err     error
}

func (i *recordingIndex) SaveObject(id string, record interface{}) error {
	i.ids = append(i.ids, id)
	i.records = append(i.records, record)
	return i.err
}
func (i *recordingIndex) DeleteObject(id string) error { i.ids = append(i.ids, id); return i.err }
func TestDeleteRebuildsResourceAndAllServicesAfterPersistence(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "index failure"}[failed], func(t *testing.T) {
			database, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer database.Close()
			mock.ExpectQuery("SELECT id, number, service_type").WithArgs(12).WillReturnRows(sqlmock.NewRows([]string{"id", "number", "service_type", "resource_id"}).AddRow(12, "+14155550100", "voice", 22))
			mock.ExpectExec("DELETE FROM public.phones").WithArgs(12).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectQuery("SELECT json_build_object").WithArgs(22).WillReturnRows(sqlmock.NewRows([]string{"json"}).AddRow(`{"resource":{"status":1},"phones":[]}`))
			if !failed {
				mock.ExpectQuery("SELECT id FROM public.services").WithArgs(22).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(33))
				mock.ExpectQuery("SELECT json_build_object").WithArgs(33).WillReturnRows(sqlmock.NewRows([]string{"json"}).AddRow(`{"service":{"status":1},"phones":[]}`))
			}
			index := &recordingIndex{}
			if failed {
				index.err = errors.New("index down")
			}
			manager := New(&db.Manager{DB: database}, index)
			router := chi.NewRouter()
			router.Delete("/phones/{id}", manager.Delete)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/phones/12", nil))
			if failed {
				require.Equal(t, 500, response.Code)
			} else {
				require.Equal(t, 204, response.Code)
				require.Equal(t, []string{"resource_22", "service_33"}, index.ids)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
