package store

import (
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func TestTrashAndSubtaskListsUseIndexes(t *testing.T) {
	db := rowsDB(t)
	type q struct {
		sql  string
		args []any
	}
	query := func(sql string, args []any) q { return q{sql, args} }
	trashed := &model.TrashKey{DeletedAt: day(1, 1), ID: "a"}
	for _, tt := range []struct {
		query q
		index string
	}{
		{query(listSubtasksQuery("a", nil, 2)), "idx_subtasks_list"},
		{query(listSubtasksQuery("a", &model.SubtaskKey{ID: "s1"}, 2)), "idx_subtasks_list"},
		{query(listTrashedTodosQuery("p", nil, 2)), "idx_todos_trash"},
		{query(listTrashedTodosQuery("p", trashed, 2)), "idx_todos_trash"},
		{query(listTrashedProjectsQuery("u", nil, 2)), "idx_project_members_user"},
		{query(listTrashedProjectsQuery("u", trashed, 2)), "idx_project_members_user"},
	} {
		plan, err := collect(t.Context(), db.Read, func(row scanner) (detail string, err error) {
			var id, parent, unused int
			err = row.Scan(&id, &parent, &unused, &detail)
			return detail, err
		}, "EXPLAIN QUERY PLAN "+tt.query.sql, tt.query.args...)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(plan, "; "); !strings.Contains(got, tt.index) {
			t.Errorf("%s: plan %s, want %s", tt.query.sql, got, tt.index)
		}
	}
}
