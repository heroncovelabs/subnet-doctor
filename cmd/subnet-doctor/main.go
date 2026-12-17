package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/heroncovelabs/subnet-doctor/internal/checks"
)

func main() {
	endpoint := flag.String("endpoint", "wss://entrypoint-finney.opentensor.ai:443", "Finney RPC endpoint URL")
	flag.Parse()

	res := checks.CheckEndpointURL(*endpoint)
	out, _ := json.MarshalIndent([]checks.Result{res}, "", "  ")
	fmt.Println(string(out))
	if res.Status == checks.StatusFail {
		os.Exit(1)
	}
}
