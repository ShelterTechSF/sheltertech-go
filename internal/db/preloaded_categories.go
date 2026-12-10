package db

import (
	"log"

	"github.com/lib/pq"
)

// Rails' HABTM preloader first reads the join rows, then attaches the fetched
// categories in that association order. A join against categories can choose a
// different scan order, even with the same data and fresh database statistics.
func (m *Manager) GetPreloadedCategoriesByResourceID(id int) []*Category {
	return m.preloadedCategories(`SELECT category_id FROM public.categories_resources WHERE resource_id = $1`, id)
}

func (m *Manager) GetPreloadedCategoriesByServiceID(id int) []*Category {
	return m.preloadedCategories(`SELECT category_id FROM public.categories_services WHERE service_id = $1`, id)
}

func (m *Manager) preloadedCategories(associationQuery string, id int) []*Category {
	rows, err := m.DB.Query(associationQuery, id)
	if err != nil {
		log.Printf("Load category associations: %v", err)
		return nil
	}
	var ids []int
	for rows.Next() {
		var categoryID int
		if err := rows.Scan(&categoryID); err != nil {
			rows.Close()
			log.Printf("Read category association: %v", err)
			return nil
		}
		ids = append(ids, categoryID)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		log.Printf("Read category associations: %v", err)
		return nil
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err = m.DB.Query(categoriesByIDsSql, pq.Array(ids))
	if err != nil {
		log.Printf("Load associated categories: %v", err)
		return nil
	}
	byID := map[int]*Category{}
	for _, category := range scanCategories(rows) {
		byID[category.Id] = category
	}
	var categories []*Category
	for _, categoryID := range ids {
		if category, ok := byID[categoryID]; ok {
			categories = append(categories, category)
		}
	}
	return categories
}
