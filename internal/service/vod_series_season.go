package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"maccms-go/internal/season"
)

// migrateVodSeriesSeason adds the series_name / season_num columns to the
// vod table (idempotent) and backfills them by parsing vod_name.
func migrateVodSeriesSeason(ctx context.Context, db gdb.DB, prefix string) error {
	table := prefix + "vod"
	if !tableExists(ctx, db, table) {
		return nil
	}

	if err := addColumnIfMissing(ctx, db, table, "series_name", "varchar(255) NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := addColumnIfMissing(ctx, db, table, "season_num", "int(10) unsigned NOT NULL DEFAULT '1'"); err != nil {
		return err
	}
	if err := addIndexIfMissing(ctx, db, table, "idx_series_season", "(`series_name`,`season_num`)"); err != nil {
		return err
	}

	rows, err := db.Model(table).Fields("vod_id", "vod_name").All()
	if err != nil {
		return err
	}
	for _, rec := range rows {
		id := gconv.Int64(rec["vod_id"])
		name := gconv.String(rec["vod_name"])
		series, seasonNum := season.Parse(name)
		if series != name || seasonNum != 1 {
			if _, err := db.Model(table).Where("vod_id", id).Data(g.Map{
				"series_name": series,
				"season_num":  seasonNum,
			}).Update(); err != nil {
				return err
			}
		}
	}
	return nil
}
