package transfer

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/jackc/pgx/v5"
)

type Options struct {
	SourceURL  string
	TargetURL  string
	VerifyOnly bool
}

func Run(ctx context.Context, options Options, logger *log.Logger) error {
	if options.TargetURL == "" {
		return errors.New("set TARGET_DATABASE_URL to the new database")
	}
	if strings.TrimSpace(options.TargetURL) == strings.TrimSpace(options.SourceURL) {
		return errors.New("TARGET_DATABASE_URL is the same as DATABASE_URL")
	}
	source, err := connect(ctx, options.SourceURL)
	if err != nil {
		return fmt.Errorf("connect to source database: %w", err)
	}
	defer source.Close(context.Background())
	target, err := connect(ctx, options.TargetURL)
	if err != nil {
		return fmt.Errorf("connect to target database: %w", err)
	}
	defer target.Close(context.Background())

	if !options.VerifyOnly {
		if err := requireEmptyTarget(ctx, target); err != nil {
			return err
		}
		logger.Printf("[INFO] Copying the database into the target")
		if err := copyDatabase(ctx, options.SourceURL, options.TargetURL); err != nil {
			return err
		}
		logger.Printf("[INFO] Copy finished, verifying")
	}
	problems, err := compareDatabases(ctx, source, target, logger)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		for index, problem := range problems {
			if index >= 50 {
				logger.Printf("[ERROR] ... and %d more", len(problems)-50)
				break
			}
			logger.Printf("[ERROR] %s", problem)
		}
		return fmt.Errorf("the target database does not match the source: %d problem(s)", len(problems))
	}
	logger.Printf("[INFO] The target database matches the source")
	return nil
}

func connect(ctx context.Context, databaseURL string) (*pgx.Conn, error) {
	connectionConfig, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	connectionConfig.RuntimeParams["timezone"] = "UTC"
	connectionConfig.RuntimeParams["datestyle"] = "ISO, MDY"
	connectionConfig.RuntimeParams["intervalstyle"] = "postgres"
	connectionConfig.RuntimeParams["extra_float_digits"] = "1"
	return pgx.ConnectConfig(ctx, connectionConfig)
}

func requireEmptyTarget(ctx context.Context, target *pgx.Conn) error {
	var tableCount int
	if err := target.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'").Scan(&tableCount); err != nil {
		return err
	}
	if tableCount > 0 {
		return fmt.Errorf("the target database already has %d table(s) in the public schema, use an empty database", tableCount)
	}
	return nil
}

func copyDatabase(ctx context.Context, sourceURL string, targetURL string) error {
	dump := exec.CommandContext(ctx, "pg_dump", "--format=custom", "--no-owner", "--no-privileges", "--dbname", sourceURL)
	restore := exec.CommandContext(ctx, "pg_restore", "--no-owner", "--no-privileges", "--single-transaction",
		"--exit-on-error", "--dbname", targetURL)
	pipe, err := dump.StdoutPipe()
	if err != nil {
		return err
	}
	restore.Stdin = pipe
	dump.Stderr, restore.Stdout, restore.Stderr = os.Stderr, os.Stdout, os.Stderr
	if err := restore.Start(); err != nil {
		return fmt.Errorf("start pg_restore: %w", err)
	}
	if err := dump.Start(); err != nil {
		restore.Process.Kill()
		restore.Wait()
		return fmt.Errorf("start pg_dump: %w", err)
	}
	dumpErr := dump.Wait()
	restoreErr := restore.Wait()
	if dumpErr != nil {
		return fmt.Errorf("pg_dump failed: %w", dumpErr)
	}
	if restoreErr != nil {
		return fmt.Errorf("pg_restore failed, the target was left unchanged: %w", restoreErr)
	}
	return nil
}
