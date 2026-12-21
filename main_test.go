// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string, target any) {
	t.Helper()
	data, err := os.ReadFile("testdata/"+name+".json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func day(t *testing.T, text string) time.Time {
	t.Helper()
	value, err := time.Parse("2006-01-02", text)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestHistoryParser(t *testing.T) {
	var raw map[string]json.RawMessage
	fixture(t,"history",&raw)
	items, err := parseHistory(raw,"all")
	if err != nil || len(items) != 4 {
		t.Fatalf("history: %v, %+v",err,items)
	}
	if items[0].References[0].Title != "Observatory" {
		t.Fatal("reference lost")
	}
	if items[3].Year != nil {
		t.Fatal("undated holiday became a dated entry")
	}
	items = filterEvents(items,Options{Order:"oldest"})
	if *items[0].Year != -120 || items[3].Year != nil {
		t.Fatal("incorrect chronology")
	}
	year := 1900
	items = filterEvents(items,Options{FromYear:&year,Search:"observatory"})
	if len(items) != 1 || *items[0].Year != 1920 {
		t.Fatal("incorrect filter")
	}
}

func TestHistoryMissingCategory(t *testing.T) {
	if _,err := parseHistory(map[string]json.RawMessage{},"events"); err == nil {
		t.Fatal("missing history schema accepted")
	}
}

func TestTop(t *testing.T) {
	var raw TopResponse
	fixture(t,"top",&raw)
	opts := Options{Language:"en",Access:"all-access",Search:"vilnius"}
	articles, err := parseTop(raw,opts,day(t,"2025-01-15"))
	if err != nil || len(articles)!=1 || articles[0].Rank!=2 || *articles[0].Views!=900 {
		t.Fatalf("ranking: %+v %v",articles,err)
	}
	if _, err := parseTop(raw,opts,day(t,"2025-01-16")); err == nil {
		t.Fatal("wrong date accepted")
	}
}

func TestViewsMissingDates(t *testing.T) {
	var raw ViewsResponse
	fixture(t,"views",&raw)
	opts := Options{Language:"en",Article:"Vilnius",Access:"all-access",Agent:"user"}
	report, err := parseViews(raw,opts,day(t,"2025-01-15"),day(t,"2025-01-18"))
	if err != nil {
		t.Fatal(err)
	}
	if report.ExpectedDays!=4 || report.ReportedDays!=3 || report.TotalViews!=300 ||
		*report.MeanViews!=100 || report.MissingDays[0]!="2025-01-16" ||
		report.Peak.Date!="2025-01-17" || report.Days[2].Views!=0 {
		t.Fatalf("wrong statistics: %+v",report)
	}
	raw.Items=append(raw.Items,raw.Items[0])
	if _,err:=parseViews(raw,opts,day(t,"2025-01-15"),day(t,"2025-01-18"));err==nil {
		t.Fatal("duplicate analytics date accepted")
	}
}

func TestEmptyViews(t *testing.T) {
	opts := Options{Language:"en",Article:"Vilnius",Access:"all-access",Agent:"user"}
	report,err := parseViews(ViewsResponse{Items:[]ViewRecord{}},opts,day(t,"2025-01-15"),day(t,"2025-01-16"))
	if err!=nil || report.MeanViews!=nil || report.Peak!=nil || len(report.MissingDays)!=2 {
		t.Fatalf("unexpected empty result: %+v %v",report,err)
	}
}

func TestURLConstruction(t *testing.T) {
	date:=day(t,"2025-01-15")
	if historyURL("en","events",date)!="https://en.wikipedia.org/api/rest_v1/feed/onthisday/events/01/15" {
		t.Fatal("incorrect history endpoint")
	}
	if topURL("lt","all-access",date)!=analyticsBase+"/top/lt.wikipedia.org/all-access/2025/01/15" {
		t.Fatal("incorrect top endpoint")
	}
	endpoint:=viewsURL("en","all-access","user","A/B? C",date,date)
	if !strings.Contains(endpoint,"A%2FB%3F_C/daily/20250115/20250115") {
		t.Fatalf("title encoding: %s",endpoint)
	}
}

func TestOptions(t *testing.T) {
	now:=day(t,"2025-01-20")
	for _,args:=range [][]string{
		{"history","-date","02-30"},
		{"history","-lang","evil.example"},
		{"history","-from-year","100","-to-year","99"},
		{"top","-date","2025-01-20"},
		{"views","-article","Vilnius","-start","2025-01-18","-end","2025-01-17"},
		{"views","-article","Vilnius","-start","2022-01-01","-end","2025-01-17"},
		{"history","-format","invalid"},
	} {
		if _,err:=parseOptions(args,now,io.Discard);err==nil {
			t.Errorf("accepted invalid options: %v",args)
		}
	}
	opts,err:=parseOptions([]string{"history","-date","02-29","-from-year","-100"},now,io.Discard)
	if err!=nil || *opts.FromYear!=-100 {
		t.Fatalf("valid leap date rejected: %v",err)
	}
}

func TestHTTP(t *testing.T) {
	server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/limited" {
			http.Error(w,"rate limit",429)
			return
		}
		if r.Header.Get("User-Agent")!="Chronicle-test/1.0" {
			t.Error("missing User-Agent")
		}
		io.WriteString(w,`{"events":[]}`)
	}))
	defer server.Close()
	client:=Client{HTTP:server.Client(),UserAgent:"Chronicle-test/1.0"}
	var data map[string]json.RawMessage
	if err:=client.GetJSON(context.Background(),server.URL,&data);err!=nil {
		t.Fatal(err)
	}
	if _,err:=parseHistory(data,"events");err!=nil {
		t.Fatal(err)
	}
	if err:=client.GetJSON(context.Background(),server.URL+"/limited",&data);err==nil {
		t.Fatal("429 ignored")
	}
}

func TestBounds(t *testing.T) {
	var v any
	if err:=decodeBounded(strings.NewReader(strings.Repeat("x",maxResponseBytes+1)),&v);err==nil {
		t.Fatal("oversized response accepted")
	}
	if err:=decodeBounded(strings.NewReader("{} trailing"),&v);err==nil {
		t.Fatal("trailing garbage accepted")
	}
}

func TestCLIHistory(t *testing.T) {
	var stdout,stderr bytes.Buffer
	args:=[]string{"history","-input","testdata/history.json","-date","01-15","-format","json","-limit","1"}
	if code:=run(context.Background(),args,&stdout,&stderr);code!=0 {
		t.Fatalf("exit %d: %s",code,stderr.String())
	}
	var report HistoryReport
	if err:=json.Unmarshal(stdout.Bytes(),&report);err!=nil {
		t.Fatal(err)
	}
	if report.Matched!=3 || report.Returned!=1 || report.Meta.InputKind!="file" || *report.Events[0].Year!=2005 {
		t.Fatalf("unexpected report: %+v",report)
	}
}

func TestViewsCSV(t *testing.T) {
	var stdout,stderr bytes.Buffer
	args:=[]string{"views","-article","Vilnius","-start","2025-01-15","-end","2025-01-18","-input","testdata/views.json","-format","csv"}
	if code:=run(context.Background(),args,&stdout,&stderr);code!=0 {
		t.Fatalf("exit %d: %s",code,stderr.String())
	}
	rows,err:=csv.NewReader(&stdout).ReadAll()
	if err!=nil || len(rows)!=5 || rows[2][5]!="" || rows[2][6]!="missing" ||
		rows[4][5]!="0" || rows[4][6]!="reported" {
		t.Fatalf("unexpected CSV: %v %v",rows,err)
	}
}

func TestTerminalControls(t *testing.T) {
	if strings.ContainsAny(terminalText("Hello\n\x1b[2J\t"),"\n\x1b\t") {
		t.Fatal("unsafe terminal output")
	}
}
