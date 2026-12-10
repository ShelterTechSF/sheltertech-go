package notes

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
func TestDeleteRebuildsEachNoteOwnerAfterPersistence(t *testing.T) {
	for _, resource := range []bool{false, true} {
		for _, failed := range []bool{false, true} {
			database, mock, err := sqlmock.New()
			require.NoError(t, err)
			ownerRows := sqlmock.NewRows([]string{"resource_id", "service_id"})
			kind := "service"
			id := 33
			if resource {
				ownerRows.AddRow(22, nil)
				kind = "resource"
				id = 22
			} else {
				ownerRows.AddRow(nil, 33)
			}
			mock.ExpectQuery("DELETE FROM public.notes.*RETURNING").WithArgs(12).WillReturnRows(ownerRows)
			mock.ExpectQuery("SELECT json_build_object").WithArgs(id).WillReturnRows(sqlmock.NewRows([]string{"json"}).AddRow(`{"` + kind + `":{"status":1},"notes":[]}`))
			index := &recordingIndex{}
			if failed {
				index.err = errors.New("index down")
			}
			manager := New(&db.Manager{DB: database}, index)
			router := chi.NewRouter()
			router.Delete("/notes/{id}", manager.Delete)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/notes/12", nil))
			if failed {
				require.Equal(t, 500, response.Code)
			} else {
				require.Equal(t, 204, response.Code)
			}
			require.Len(t, index.ids, 1)
			require.NoError(t, mock.ExpectationsWereMet())
			database.Close()
		}
	}
}
