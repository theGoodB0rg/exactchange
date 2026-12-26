// Command exactchange-server runs the ExactChange dashboard: a local web app
// that runs the payment tests against a target you choose, shows the result as
// plain money (paid in vs credited), keeps a history, and exports reports.
//
//	exactchange-server                    # http://127.0.0.1:7070
//	exactchange-server -addr 127.0.0.1:9000 -db runs.db
//
// It binds loopback by default. The dashboard tests whatever target you type,
// so expose it beyond localhost only on a network you trust.
package main

import (
	"log"
	"net/http"
	"time"

	"flag"

	"github.com/theGoodB0rg/exactchange/internal/api"
	"github.com/theGoodB0rg/exactchange/internal/store"
	"github.com/theGoodB0rg/exactchange/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:7070", "address to listen on")
	dbPath := flag.String("db", "exactchange.db", "SQLite file for run history (\":memory:\" for none)")
	flag.Parse()

	st, err := store.OpenSQLite(*dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	srv := api.New(st, http.FileServerFS(web.FS()))
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("ExactChange dashboard on http://%s  (history: %s)", *addr, *dbPath)
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
