// Package enginetest wires the real engine to test databases.
package enginetest

import (
	"database/sql"
	"log/slog"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"optionsbacktest/engine"
	"optionsbacktest/repository"
)

// New builds an engine using the supplied test database.
func New(db *sql.DB) *engine.Engine {
	return engine.NewEngine(repository.NewRepository(db, slog.New(slog.DiscardHandler)))
}

// NewMock verifies SQL expectations and closes the database when the test ends.
func NewMock(t testing.TB) (*engine.Engine, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return New(db), mock
}
