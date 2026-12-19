package main

import (
	"flag"
	"io"
	"reflect"
	"testing"
	"time"
)

func TestParseArgsAcceptsFlagsAfterHosts(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantHosts []string
		wantWeb   bool
		wantPort  int
	}{
		{name: "documented example", args: []string{"myHost", "myOtherHost", "--web"}, wantHosts: []string{"myHost", "myOtherHost"}, wantWeb: true, wantPort: 8080},
		{name: "flags between hosts", args: []string{"a", "-p", "9000", "b", "-w"}, wantHosts: []string{"a", "b"}, wantWeb: true, wantPort: 9000},
		{name: "flags first", args: []string{"--web", "a"}, wantHosts: []string{"a"}, wantWeb: true, wantPort: 8080},
		{name: "terminator keeps the rest positional", args: []string{"-w", "--", "a", "-p"}, wantHosts: []string{"a", "-p"}, wantWeb: true, wantPort: 8080},
		{name: "no arguments", args: nil, wantHosts: nil, wantPort: 8080},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := flag.NewFlagSet("rigwatch", flag.ContinueOnError)
			fs.SetOutput(io.Discard)
			var web bool
			var port int
			fs.BoolVar(&web, "w", false, "")
			fs.BoolVar(&web, "web", false, "")
			fs.IntVar(&port, "p", 8080, "")

			hosts, err := parseArgs(fs, tt.args)
			if err != nil {
				t.Fatalf("parseArgs(%v) returned error: %v", tt.args, err)
			}
			if !reflect.DeepEqual(hosts, tt.wantHosts) || web != tt.wantWeb || port != tt.wantPort {
				t.Fatalf("parseArgs(%v) = hosts %v, web %v, port %d; want hosts %v, web %v, port %d",
					tt.args, hosts, web, port, tt.wantHosts, tt.wantWeb, tt.wantPort)
			}
		})
	}
}

func TestValidateInterval(t *testing.T) {
	tests := []struct {
		name    string
		seconds float64
		want    time.Duration
	}{
		{name: "rejects below minimum", seconds: 0.009, want: 0},
		{name: "accepts minimum", seconds: 0.01, want: 10 * time.Millisecond},
		{name: "accepts decimal seconds", seconds: 0.5, want: 500 * time.Millisecond},
		{name: "accepts normal seconds", seconds: 5, want: 5 * time.Second},
		{name: "accepts maximum", seconds: 3600, want: time.Hour},
		{name: "rejects above maximum", seconds: 3600.001, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validateInterval(tt.seconds); got != tt.want {
				t.Fatalf("validateInterval(%v) = %v, want %v", tt.seconds, got, tt.want)
			}
		})
	}
}
