package change_tracking

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect"
	"github.com/skudra-go/ant/tests/features/fixture"
)

// Phase is an enum, a type of its own on PostgreSQL.
type Phase string

// Chore has a column of every kind whose type a bound value has to take from the
// table: text that is not text, numbers of several sizes, and NULLs.
type Chore struct {
	Code      string
	Name      string
	Rank      int32
	Weight    float64
	Done      bool
	Phase     Phase
	Due       *time.Time
	Note      *string
	Data      []byte
	Meta      ant.JSON[map[string]int]
	Slot      int64 `ant:"unique"`
	UpdatedAt time.Time
}

func (Chore) Configure(b *ant.ModelBuilder[Chore]) {
	b.Key(&Chores.Code)
	b.Column(&Chores.Phase).Enum("chore_phase", "open", "done")
}

// Chores is Chore's probe.
var Chores = ant.Fields[Chore]()

// Lease has a version, so each row is checked by itself.
type Lease struct {
	ID      int64
	Name    string
	Version int64 `ant:"version"`
}

// Booth has a key of two columns.
type Booth struct {
	Hall int64
	Row  int64
	Name string
}

func (Booth) Configure(b *ant.ModelBuilder[Booth]) {
	b.CompositeKey(ant.F(&Booths.Hall), ant.F(&Booths.Row))
	b.Filter("named", func(context.Context) ant.Cond { return ant.Ne(&Booths.Name, "locked") })
}

// Booths is Booth's probe.
var Booths = ant.Fields[Booth]()

// ChoreDB holds them.
type ChoreDB struct {
	ant.Context
	Chores ant.Table[Chore]
	Leases ant.Table[Lease]
	Booths ant.Table[Booth]
}

// updates counts the UPDATE statements a context runs.
type updates struct {
	mu sync.Mutex
	n  int
}

func (u *updates) Before(ctx context.Context, s *ant.Statement) (context.Context, error) {
	if strings.HasPrefix(s.SQL, "UPDATE") {
		u.mu.Lock()
		u.n++
		u.mu.Unlock()
	}

	return ctx, nil
}

func (*updates) After(context.Context, *ant.Statement, ant.Outcome) {}

func (u *updates) taken() int {
	u.mu.Lock()
	defer u.mu.Unlock()

	n := u.n
	u.n = 0

	return n
}

func openChores(t *testing.T, target fixture.Target) (*ChoreDB, *updates) {
	t.Helper()

	seen := &updates{}
	db := fixture.Open[ChoreDB](t, target, ant.WithTracking(true), ant.WithInterceptor(seen))
	require.NoError(t, db.EnsureCreated(t.Context()))

	return db, seen
}

func addChores(t *testing.T, db *ChoreDB, n int) []*Chore {
	t.Helper()

	out := make([]*Chore, n)

	for i := range out {
		out[i] = &Chore{
			Code:  fmt.Sprintf("c%04d", i),
			Name:  "chore",
			Phase: "open",
			Data:  []byte{1},
			Meta:  ant.JSON[map[string]int]{V: map[string]int{"n": i}},
			Slot:  int64(i),
		}
	}

	_, err := db.Chores.InsertMany(t.Context(), out)
	require.NoError(t, err)

	require.NoError(t, db.ClearTracked(t.Context()))

	rows, err := db.Chores.OrderBy(&Chores.Code).All(t.Context())
	require.NoError(t, err)
	require.Len(t, rows, n)

	return rows
}

// Rows whose same columns changed are written together, on the databases that
// can join an UPDATE to a list of values, and one by one on the others.
func TestChangedRowsAreWrittenTogether(t *testing.T) {
	fixture.Each(t, func(t *testing.T, target fixture.Target) {
		ctx := t.Context()
		db, seen := openChores(t, target)
		rows := addChores(t, db, 450)
		together := dialect.SyntaxOf(target.Dialect).UpdateFrom

		count := func(t *testing.T, batches, alone int) {
			t.Helper()

			if together {
				require.Equal(t, batches, seen.taken())
			} else {
				require.Equal(t, alone, seen.taken())
			}
		}

		// reread checks that the database holds what the context does.
		reread := func(t *testing.T) []*Chore {
			t.Helper()

			fresh, err := db.Chores.NoTracking().OrderBy(&Chores.Code).All(ctx)
			require.NoError(t, err)
			require.Len(t, fresh, len(rows))

			return fresh
		}

		seen.taken()

		t.Run("values of every type", func(t *testing.T) {
			due := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)

			for i, r := range rows {
				r.Name = fmt.Sprintf("it's %d", i)
				r.Rank = int32(-i - 1)
				r.Weight = float64(i) + 0.25
				r.Done = true
				r.Phase = "done"
				r.Note = new(fmt.Sprint("note ", i))
				r.Data = []byte{0, byte(i)}
				r.Meta.V = map[string]int{"m": i}
				r.Due = &due
			}

			require.NoError(t, db.SaveChanges(ctx))
			count(t, 3, 450) // 200 rows at a time

			for i, r := range reread(t) {
				want := rows[i]
				require.Equal(t, want.Name, r.Name)
				require.Equal(t, want.Rank, r.Rank)
				require.Equal(t, want.Weight, r.Weight)
				require.True(t, r.Done)
				require.Equal(t, Phase("done"), r.Phase)
				require.Equal(t, want.Note, r.Note)
				require.Equal(t, want.Data, r.Data)
				require.Equal(t, want.Meta.V, r.Meta.V)
				require.True(t, due.Equal(*r.Due))
				require.False(t, r.UpdatedAt.IsZero(), "stamped, as a single row is")
				require.WithinDuration(t, want.UpdatedAt, r.UpdatedAt, time.Millisecond)
			}
		})

		t.Run("NULL, the zero value, and unchanged rows between", func(t *testing.T) {
			for i, r := range rows {
				if i%2 == 0 {
					r.Note, r.Rank = nil, 0
				}
			}

			require.NoError(t, db.SaveChanges(ctx))
			count(t, 2, 225)

			for i, r := range reread(t) {
				require.Equal(t, i%2 == 0, r.Note == nil)
				require.Equal(t, i%2 == 0, r.Rank == 0)
			}

			require.False(t, fixture.HasChanges(t, db))
		})

		t.Run("other columns are another statement", func(t *testing.T) {
			rows[0].Name, rows[1].Name = "x", "x"
			rows[2].Done, rows[3].Done = false, false
			rows[4].Name = "y"

			require.NoError(t, db.SaveChanges(ctx))
			count(t, 3, 5)

			got := reread(t)
			require.Equal(t, "x", got[1].Name)
			require.False(t, got[3].Done)
			require.Equal(t, "y", got[4].Name)
		})

		// Moved up one by one, each to the slot the one before it has left. The
		// rows of one statement are written in no given order.
		t.Run("a unique column is written row by row", func(t *testing.T) {
			for i := range 20 {
				rows[i].Slot = int64(i) - 1
			}

			require.NoError(t, db.SaveChanges(ctx))
			require.Equal(t, 20, seen.taken())
			require.Equal(t, int64(18), reread(t)[19].Slot)
		})

		t.Run("a missing row fails the save and is named", func(t *testing.T) {
			_, err := db.Chores.NoTracking().Where(ant.Eq(&Chores.Code, "c0007")).Delete(ctx)
			require.NoError(t, err)

			for _, r := range rows[5:10] {
				r.Name = "late"
			}

			err = db.SaveChanges(ctx)

			var conflict *ant.ConcurrencyError
			require.ErrorAs(t, err, &conflict)
			require.Equal(t, "c0007", conflict.Key)

			left, err := db.Chores.NoTracking().Where(ant.Eq(&Chores.Name, "late")).Count(ctx)
			require.NoError(t, err)
			require.Zero(t, left, "the save is all or nothing")

			// Still changed, so the next save writes the rest.
			require.NoError(t, ant.Detach(ctx, db, rows[7]))
			require.NoError(t, db.SaveChanges(ctx))

			left, err = db.Chores.NoTracking().Where(ant.Eq(&Chores.Name, "late")).Count(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 4, left)
		})

		t.Run("a rollback takes it back", func(t *testing.T) {
			stop := errors.New("stop")

			err := db.Tx(ctx, func(tx *ChoreDB) error {
				for _, r := range rows[20:30] {
					r.Name = "never"
				}

				if err := tx.SaveChanges(ctx); err != nil {
					return err
				}

				return stop
			})
			require.ErrorIs(t, err, stop)
			require.True(t, fixture.HasChanges(t, db), "the rows are to be written again")
			require.NoError(t, db.SaveChanges(ctx))

			n, err := db.Chores.NoTracking().Where(ant.Eq(&Chores.Name, "never")).Count(ctx)
			require.NoError(t, err)
			require.EqualValues(t, 10, n)
		})
	})
}

func TestRowsWrittenByThemselves(t *testing.T) {
	fixture.Each(t, func(t *testing.T, target fixture.Target) {
		ctx := t.Context()
		db, seen := openChores(t, target)

		t.Run("with a version", func(t *testing.T) {
			leases := []*Lease{{Name: "a"}, {Name: "b"}, {Name: "c"}}
			require.NoError(t, db.Leases.Insert(ctx, leases...))

			for _, l := range leases {
				l.Name += "!"
			}

			seen.taken()
			require.NoError(t, db.SaveChanges(ctx))
			require.Equal(t, 3, seen.taken())
		})

		t.Run("two columns in the key, and a filter", func(t *testing.T) {
			booths := []*Booth{
				{Hall: 1, Row: 1, Name: "a"},
				{Hall: 1, Row: 2, Name: "b"},
				{Hall: 2, Row: 1, Name: "c"},
			}
			require.NoError(t, db.Booths.Insert(ctx, booths...))

			for _, s := range booths {
				s.Name += "!"
			}

			seen.taken()
			require.NoError(t, db.SaveChanges(ctx))

			if dialect.SyntaxOf(target.Dialect).UpdateFrom {
				require.Equal(t, 1, seen.taken())
			}

			got, err := db.Booths.NoTracking().
				OrderBy(&Booths.Hall).ThenBy(&Booths.Row).
				All(ctx)
			require.NoError(t, err)

			for i, name := range []string{"a!", "b!", "c!"} {
				require.Equal(t, name, got[i].Name)
			}

			// A row the filter hides is not the save's to write.
			_, err = db.Booths.NoTracking().
				Where(ant.Eq(&Booths.Hall, 2)).
				Update(ctx, ant.Set(&Booths.Name, "locked"))
			require.NoError(t, err)

			for _, s := range booths {
				s.Name += "?"
			}

			require.ErrorIs(t, db.SaveChanges(ctx), ant.ErrConcurrency)
		})
	})
}
