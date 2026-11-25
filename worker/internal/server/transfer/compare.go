package transfer

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/jackc/pgx/v5"
)

type tableSummary struct {
	rows     int64
	checksum string
}

func compareDatabases(ctx context.Context, source *pgx.Conn, target *pgx.Conn, logger *log.Logger) ([]string, error) {
	sourceTables, err := listTables(ctx, source)
	if err != nil {
		return nil, err
	}
	targetTables, err := listTables(ctx, target)
	if err != nil {
		return nil, err
	}
	problems := []string{}
	for _, table := range targetTables {
		if !slices.Contains(sourceTables, table) {
			problems = append(problems, fmt.Sprintf("table %s exists only in the target", table))
		}
	}
	for _, table := range sourceTables {
		if !slices.Contains(targetTables, table) {
			problems = append(problems, fmt.Sprintf("table %s is missing from the target", table))
			continue
		}
		sourceSummary, err := summarizeTable(ctx, source, table)
		if err != nil {
			return problems, fmt.Errorf("read %s from the source: %w", table, err)
		}
		targetSummary, err := summarizeTable(ctx, target, table)
		if err != nil {
			return problems, fmt.Errorf("read %s from the target: %w", table, err)
		}
		logger.Printf("[INFO] %-36s %12d rows in source, %12d rows in target", table, sourceSummary.rows, targetSummary.rows)
		if sourceSummary.rows != targetSummary.rows {
			problems = append(problems, fmt.Sprintf("table %s has %d rows in the source but %d in the target",
				table, sourceSummary.rows, targetSummary.rows))
		} else if sourceSummary.checksum != targetSummary.checksum {
			problems = append(problems, fmt.Sprintf("table %s has the same row count but different contents", table))
		}
	}
	sequenceProblems, err := compareSequences(ctx, source, target)
	if err != nil {
		return problems, err
	}
	return append(problems, sequenceProblems...), nil
}

func listTables(ctx context.Context, connection *pgx.Conn) ([]string, error) {
	rows, err := connection.Query(ctx, "SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func summarizeTable(ctx context.Context, connection *pgx.Conn, table string) (tableSummary, error) {
	name := pgx.Identifier{"public", table}.Sanitize()
	var summary tableSummary
	err := connection.QueryRow(ctx,
		"SELECT count(*), coalesce(sum(hashtextextended(row_value::text, 0)::numeric), 0)::text FROM "+name+" AS row_value").
		Scan(&summary.rows, &summary.checksum)
	return summary, err
}

func readSequences(ctx context.Context, connection *pgx.Conn) (map[string]string, error) {
	rows, err := connection.Query(ctx,
		"SELECT sequencename, coalesce(last_value::text, 'unused') FROM pg_sequences WHERE schemaname = 'public'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sequences := map[string]string{}
	for rows.Next() {
		var name, lastValue string
		if err := rows.Scan(&name, &lastValue); err != nil {
			return nil, err
		}
		sequences[name] = lastValue
	}
	return sequences, rows.Err()
}

func compareSequences(ctx context.Context, source *pgx.Conn, target *pgx.Conn) ([]string, error) {
	sourceSequences, err := readSequences(ctx, source)
	if err != nil {
		return nil, err
	}
	targetSequences, err := readSequences(ctx, target)
	if err != nil {
		return nil, err
	}
	problems := []string{}
	for name, sourceValue := range sourceSequences {
		targetValue, found := targetSequences[name]
		if !found {
			problems = append(problems, fmt.Sprintf("sequence %s is missing from the target", name))
		} else if targetValue != sourceValue {
			problems = append(problems, fmt.Sprintf("sequence %s is at %s in the source but %s in the target", name, sourceValue, targetValue))
		}
	}
	return problems, nil
}
