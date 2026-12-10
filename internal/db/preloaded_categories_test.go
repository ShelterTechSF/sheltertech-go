package db

import (
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestPreloadedCategoriesRetainJoinRowOrder(t *testing.T) {
	for _, owner := range []string{"resource", "service"} {
		t.Run(owner, func(t *testing.T) {
			database, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer database.Close()
			manager := &Manager{DB: database}
			query := `SELECT category_id FROM public.categories_` + owner + `s WHERE ` + owner + `_id = $1`
			mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(42).
				WillReturnRows(sqlmock.NewRows([]string{"category_id"}).AddRow(178).AddRow(16).AddRow(178).AddRow(999))
			// The category lookup returns a different order. Missing targets are
			// omitted and repeated association rows remain repeated, as in Rails.
			mock.ExpectQuery(regexp.QuoteMeta(categoriesByIDsSql)).WithArgs("{178,16,178,999}").
				WillReturnRows(sqlmock.NewRows([]string{"id", "name", "top_level", "featured"}).
					AddRow(16, "Internet", false, false).AddRow(178, "Seniors", true, false))
			var got []*Category
			if owner == "resource" {
				got = manager.GetPreloadedCategoriesByResourceID(42)
			} else {
				got = manager.GetPreloadedCategoriesByServiceID(42)
			}
			require.Len(t, got, 3)
			require.Equal(t, []int{178, 16, 178}, []int{got[0].Id, got[1].Id, got[2].Id})
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPreloadedCategoriesWithNoAssociations(t *testing.T) {
	database, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer database.Close()
	mock.ExpectQuery("SELECT category_id FROM public.categories_resources").WithArgs(42).
		WillReturnRows(sqlmock.NewRows([]string{"category_id"}))
	require.Empty(t, (&Manager{DB: database}).GetPreloadedCategoriesByResourceID(42))
	require.NoError(t, mock.ExpectationsWereMet())
}
