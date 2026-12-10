package crawler

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/stdlib"
)

const pgRebindDriverName = "pgx-rebind"

func init() {
	sql.Register(pgRebindDriverName, &pgRebindDriver{base: stdlib.GetDefaultDriver()})
}

// rebindQuestionToDollar rewrites '?' positional placeholders to PostgreSQL '$1, $2, ...'
// while ignoring single-quoted string literals and SQL line comments.
func rebindQuestionToDollar(query string) string {
	if !strings.ContainsRune(query, '?') {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	argIdx := 1
	inSingleQuote := false
	inLineComment := false

	for i := 0; i < len(query); i++ {
		ch := query[i]
		if inLineComment {
			b.WriteByte(ch)
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}
		if inSingleQuote {
			b.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(query) && query[i+1] == '\'' {
					b.WriteByte(query[i+1])
					i++
				} else {
					inSingleQuote = false
				}
			}
			continue
		}
		if ch == '-' && i+1 < len(query) && query[i+1] == '-' {
			inLineComment = true
			b.WriteString("--")
			i++
			continue
		}
		if ch == '\'' {
			inSingleQuote = true
			b.WriteByte(ch)
			continue
		}
		if ch == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(argIdx))
			argIdx++
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

type pgRebindDriver struct {
	base driver.Driver
}

func (d *pgRebindDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}
	return &pgRebindConn{Conn: conn}, nil
}

func (d *pgRebindDriver) OpenConnector(name string) (driver.Connector, error) {
	if dc, ok := d.base.(driver.DriverContext); ok {
		c, err := dc.OpenConnector(name)
		if err != nil {
			return nil, err
		}
		return &pgRebindConnector{base: c, drv: d}, nil
	}
	return &pgRebindConnector{name: name, drv: d}, nil
}

type pgRebindConnector struct {
	base driver.Connector
	name string
	drv  *pgRebindDriver
}

func (c *pgRebindConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if c.base != nil {
		conn, err := c.base.Connect(ctx)
		if err != nil {
			return nil, err
		}
		return &pgRebindConn{Conn: conn}, nil
	}
	return c.drv.Open(c.name)
}

func (c *pgRebindConnector) Driver() driver.Driver {
	return c.drv
}

type pgRebindConn struct {
	driver.Conn
}

func (c *pgRebindConn) Prepare(query string) (driver.Stmt, error) {
	return c.Conn.Prepare(rebindQuestionToDollar(query))
}

func (c *pgRebindConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	q := rebindQuestionToDollar(query)
	if pc, ok := c.Conn.(driver.ConnPrepareContext); ok {
		return pc.PrepareContext(ctx, q)
	}
	return c.Conn.Prepare(q)
}

func (c *pgRebindConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	q := rebindQuestionToDollar(query)
	if ec, ok := c.Conn.(driver.ExecerContext); ok {
		return ec.ExecContext(ctx, q, args)
	}
	return nil, driver.ErrSkip
}

func (c *pgRebindConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	q := rebindQuestionToDollar(query)
	if qc, ok := c.Conn.(driver.QueryerContext); ok {
		return qc.QueryContext(ctx, q, args)
	}
	return nil, driver.ErrSkip
}

func (c *pgRebindConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if bt, ok := c.Conn.(driver.ConnBeginTx); ok {
		return bt.BeginTx(ctx, opts)
	}
	return c.Conn.Begin()
}

func (c *pgRebindConn) Ping(ctx context.Context) error {
	if p, ok := c.Conn.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func (c *pgRebindConn) ResetSession(ctx context.Context) error {
	if r, ok := c.Conn.(driver.SessionResetter); ok {
		return r.ResetSession(ctx)
	}
	return nil
}

func (c *pgRebindConn) CheckNamedValue(nv *driver.NamedValue) error {
	if cv, ok := c.Conn.(driver.NamedValueChecker); ok {
		return cv.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}
