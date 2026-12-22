package compare

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/skudra-go/ant"
	entuser "github.com/skudra-go/ant/tools/compare/ent/user"
)

func pool(b *testing.B) *pgxpool.Pool {
	dsn := os.Getenv("ANT_PG_DSN")
	if dsn == "" {
		dsn = "postgres://ant:ant@127.0.0.1:55432/ant_test?sslmode=disable"
	}
	p, err := pgxpool.New(context.Background(), dsn+"&search_path=ant_compare&synchronous_commit=off")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(p.Close)
	return p
}

func nativeUsers(b *testing.B, rows pgx.Rows, err error, n int) []*User {
	if err != nil {
		b.Fatal(err)
	}
	defer rows.Close()
	out := make([]*User, 0, n)
	for rows.Next() {
		u := new(User)
		if err := rows.Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.Name, &u.Email, &u.Age, &u.Bio); err != nil {
			b.Fatal(err)
		}
		out = append(out, u)
	}
	if rows.Err() != nil || len(out) != n {
		b.Fatal(rows.Err(), len(out))
	}
	return out
}

func BenchmarkNative(b *testing.B) {
	setup(b)
	p, ctx := pool(b), context.Background()
	b.Run("Read1000", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			rows, err := p.Query(ctx, "SELECT "+columns+" FROM users")
			nativeUsers(b, rows, err, 1000)
		}
	})
	b.Run("FindOne", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			rows, err := p.Query(ctx, "SELECT "+columns+" FROM users WHERE id = $1", int64(500))
			nativeUsers(b, rows, err, 1)
		}
	})
	b.Run("Include100", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			rows, err := p.Query(ctx, "SELECT "+columns+" FROM users ORDER BY id LIMIT 100")
			users := nativeUsers(b, rows, err, 100)
			ids, by := make([]int64, 100), make(map[int64]*User, 100)
			for i, u := range users {
				ids[i], by[u.ID] = u.ID, u
			}
			rows, err = p.Query(ctx, "SELECT id, created_at, updated_at, user_id, title FROM posts WHERE user_id = ANY($1)", ids)
			if err != nil {
				b.Fatal(err)
			}
			for rows.Next() {
				var q Post
				if err := rows.Scan(&q.ID, &q.CreatedAt, &q.UpdatedAt, &q.UserID, &q.Title); err != nil {
					b.Fatal(err)
				}
				by[q.UserID].Posts = append(by[q.UserID].Posts, q)
			}
			rows.Close()
		}
	})
}

func BenchmarkFindVaried(b *testing.B) {
	l, ctx := setup(b), context.Background()
	i := int64(0)
	next := func() int64 { i++; return i%1000 + 1 }
	b.Run("sql", func(b *testing.B) {
		for b.Loop() {
			rows, err := l.plain.QueryContext(ctx, "SELECT "+columns+" FROM users WHERE id = $1", next())
			if err != nil {
				b.Fatal(err)
			}
			scanUsers(b, rows, 1)
		}
	})
	b.Run("ant-notrack", func(b *testing.B) {
		for b.Loop() {
			if _, err := l.ant.Users.NoTracking().Find(ctx, next()); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("bun", func(b *testing.B) {
		for b.Loop() {
			u := new(User)
			if err := l.bun.NewSelect().Model(u).Where("id = ?", next()).Scan(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ent", func(b *testing.B) {
		for b.Loop() {
			if _, err := l.ent.User.Query().Where(entuser.ID(next())).Only(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
	_ = ant.Eq[int64]
}
