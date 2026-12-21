package loading

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/tests/features/fixture"
)

// Zone is an enum used as a key.
type Zone string

// Region has an enum key.
type Region struct {
	Zone  Zone
	Shops []Shop
}

// Shop has a UUID key.
type Shop struct {
	ID         uuid.UUID
	RegionZone Zone
	Stamps     []Stamp
}

// Stamp has a text key, and a UUID for its shop.
type Stamp struct {
	Code   string
	ShopID uuid.UUID
}

// Regions, Shops and Stamps are the probes.
var (
	Regions = ant.Fields[Region]()
	Shops   = ant.Fields[Shop]()
	Stamps  = ant.Fields[Stamp]()
)

func (Region) Configure(b *ant.ModelBuilder[Region]) {
	b.Key(&Regions.Zone)
	b.Column(&Regions.Zone).Enum("zone", "north", "south", "west")
	b.HasMany(&Regions.Shops).ForeignKey(&Shops.RegionZone)
}

func (Shop) Configure(b *ant.ModelBuilder[Shop]) {
	b.Column(&Shops.RegionZone).Enum("zone", "north", "south", "west")
}

func (Stamp) Configure(b *ant.ModelBuilder[Stamp]) { b.Key(&Stamps.Code) }

// MapDB holds them.
type MapDB struct {
	ant.Context
	Regions ant.Table[Region]
	Shops   ant.Table[Shop]
	Stamps  ant.Table[Stamp]
}

// Include finds the related rows whatever type the key's column has. On
// PostgreSQL the keys go as one array, of the column's own type.
func TestIncludeByOtherKeys(t *testing.T) {
	fixture.Each(t, func(t *testing.T, target fixture.Target) {
		ctx := t.Context()
		db := fixture.Open[MapDB](t, target)
		require.NoError(t, db.EnsureCreated(ctx))

		require.NoError(t, db.Regions.Insert(ctx,
			&Region{Zone: "north"},
			&Region{Zone: "south"},
			&Region{Zone: "west"},
		))

		for i, zone := range []Zone{"north", "north", "south"} {
			shop := &Shop{ID: uuid.New(), RegionZone: zone}
			require.NoError(t, db.Shops.Insert(ctx, shop))

			require.NoError(t, db.Stamps.Insert(ctx, &Stamp{
				Code:   string(rune('a' + i)),
				ShopID: shop.ID,
			}))
		}

		regions, err := db.Regions.Include(
			&Regions.Shops,
			func(q *ant.Query[Shop]) *ant.Query[Shop] { return q.Include(&Shops.Stamps) },
		).All(ctx)
		require.NoError(t, err)
		require.Len(t, regions, 3)

		found := map[Zone]int{}

		for _, r := range regions {
			found[r.Zone] = len(r.Shops)

			for _, s := range r.Shops {
				require.Len(t, s.Stamps, 1)
				require.Equal(t, s.ID, s.Stamps[0].ShopID)
			}
		}

		require.Equal(t, map[Zone]int{"north": 2, "south": 1, "west": 0}, found)
	})
}
