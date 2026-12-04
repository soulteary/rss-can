package parser

import (
	"strings"
	"testing"
)

func TestNuxtArticleCardsResolveArgumentsAndPreserveVisibleText(t *testing.T) {
	input := `<script>window.__NUXT__=(function(t, name, id){
	return {stories:[
		{story_info:{title:t,story_show_user_name:name,summary:"More\u0020news",created_at:"2026-12-04 08:20 分享"},story_id:id},
		{story_info:{title:"Fallback ID",id:"42"}},
		{story_info:{title:"Ignored",id:"unknown"}}
	]};
}("Today <tomorrow>","A & B","17"));</script>`
	got, ok := nuxtStoriesAsArticleHTML(input)
	if !ok {
		t.Fatal("Nuxt articles were not read")
	}
	for _, fragment := range []string{"/view/17", "Today &lt;tomorrow&gt;", "A &amp; B", "2026-12-04T08:20:00+08:00", "More news", "/view/42", "Fallback ID"} {
		if !strings.Contains(got, fragment) {
			t.Errorf("missing %q in %s", fragment, got)
		}
	}
	if strings.Contains(got, "Ignored") || strings.Count(got, "class=\"story-item\"") != 2 {
		t.Fatalf("unexpected article in %s", got)
	}
}

func TestNuxtCallRejectsIncompleteSyntax(t *testing.T) {
	for _, input := range []string{
		"(() => 0)()", "(function(2){}())", "(function(a:b){}())", "(function(a)b())",
		"(function(a){\"unterminated}())", "(function(a){}a)", "(function(a){}(\"unterminated)",
		"(function(a){}([a))",
	} {
		if _, _, _, ok := parseNuxtCall(input); ok {
			t.Errorf("accepted incomplete function call %q", input)
		}
	}
}

func TestNuxtFieldsAcceptQuotedTokensIdentifiersAndSignedIntegers(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{`name: "quoted \"title\""`, `"quoted \"title\""`}, {`name: $id`, `$id`},
		{`name: -17,other:1`, "-17"}, {`name:`, ""}, {`name:  `, ""}, {`name:'incomplete`, ""},
		{`name: []`, ""}, {`other:5`, ""},
	} {
		got, ok := readField(tc.source, "name:")
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("%s: got %q, %v, want %q", tc.source, got, ok, tc.want)
		}
	}
}

func TestUnescapeJSStringConvertsEscapesAndRejectsBrokenStrings(t *testing.T) {
	if got, ok := unescapeJSString(`"first\nsecond\r\t\u2603\""`); !ok || got != "first\nsecond\r\t☃\"" {
		t.Fatalf("unexpected escaped string %q, %v", got, ok)
	}
	for _, token := range []string{`"`, `"mismatch'`, `"trailing\"`, `"\u12"`, `"\uzz12"`} {
		if _, ok := unescapeJSString(token); ok {
			t.Errorf("accepted invalid token %q", token)
		}
	}
}

func TestNuxtMalformedArticleListsStayUnparsed(t *testing.T) {
	for _, input := range []string{
		"<article>ordinary HTML</article>",
		`<script>window.__NUXT__=(function(t,id){return {story_info:{title:t,id:id}}}("Title"));</script>`,
		`<script>window.__NUXT__=(function(t){return {story_info:{title:t,id:0}}}(""));</script>`,
	} {
		if got, ok := nuxtStoriesAsArticleHTML(input); ok || got != "" {
			t.Errorf("unexpected parse result %q, %v", got, ok)
		}
	}
}
