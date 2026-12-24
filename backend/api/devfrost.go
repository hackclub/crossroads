package api

// Dev mode: buttons under the frost notice on Home, to play the frost
// through without real ships (FrostDev.svelte). Only mounted when
// DEV_MODE=1 (main.go).

import (
	"math/rand/v2"
	"net/http"

	"github.com/scherepi/crossroads-backend/auth"
	"github.com/scherepi/crossroads-backend/db"
	"github.com/scherepi/crossroads-backend/respond"
)

// DevFrost is POST /dev/frost, by action:
//   - "ship": the signed-in person ships `hours` now (waiting for review),
//     so they earn the embers for them.
//   - "others": other participants ship `hours` between them and lay the
//     embers in handfuls on frozen grants picked at random, as far as the
//     ice goes.
//   - "reset": every ember anyone laid is taken back, and every grant is
//     frozen again.
//
// It answers as GET /api/frost does.
func (a *API) DevFrost(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action string `json:"action"`
		Hours  int64  `json:"hours"`
	}
	if !decode(w, r, &body) {
		return
	}
	ctx := r.Context()
	me := auth.User(ctx).ID
	var err error
	switch body.Action {
	case "ship":
		err = a.Queries.DevFrostShip(ctx, db.DevFrostShipParams{UserID: me, Seconds: int32(max(1, body.Hours) * 3600)})
	case "reset":
		if err = a.Queries.DevResetFrostEmbers(ctx); err == nil {
			err = a.Queries.DevResetFrostGrants(ctx)
		}
	case "others":
		err = a.devOthersLay(r, me, max(1, body.Hours)*FrostEmbersPerHour)
	default:
		respond.Error(w, http.StatusUnprocessableEntity, `Use "ship", "others" or "reset".`)
		return
	}
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	a.frost(w, r)
}

func (a *API) devOthersLay(r *http.Request, me int64, embers int64) error {
	ctx := r.Context()
	others, err := a.Queries.DevFrostOthers(ctx, me)
	if err != nil || len(others) == 0 {
		return err
	}
	tx, err := a.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op once committed
	q := a.Queries.WithTx(tx)
	if err := q.LockFrostEmbers(ctx); err != nil {
		return err
	}
	book, err := a.frostBook(ctx, q)
	if err != nil {
		return err
	}
	left := map[string]int64{}
	for id, gr := range book.grants {
		if !gr.Thawed {
			left[id] = a.Frost.ice() - gr.Melted
		}
	}
	shipped := map[int64]int64{} // the embers each of them laid, to ship the hours for
	for embers > 0 {
		var open []string
		for _, id := range a.Frost.grants() {
			if left[id] > 0 {
				open = append(open, id)
			}
		}
		if len(open) == 0 {
			break
		}
		grant := open[rand.IntN(len(open))]
		handful := min(embers, left[grant], 200+rand.Int64N(1500))
		who := others[rand.IntN(len(others))]
		if err := q.LayFrostEmbers(ctx, db.LayFrostEmbersParams{UserID: who, GrantID: grant, Embers: int32(handful)}); err != nil {
			return err
		}
		shipped[who] += handful
		left[grant] -= handful
		embers -= handful
	}
	// Embers only count as far as what was shipped earns them.
	for who, n := range shipped {
		if err := q.DevFrostShip(ctx, db.DevFrostShipParams{UserID: who, Seconds: int32(n * 3600 / FrostEmbersPerHour)}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
