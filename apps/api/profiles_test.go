package main

import "testing"

func TestCatalogRouting(t *testing.T) {
	if len(catalogProfiles) != 20 {
		t.Fatal(len(catalogProfiles))
	}
	for name, p := range catalogProfiles {
		if p.Temperature < 0.1 || p.Temperature > 0.5 || p.preferGroq("hello") != (p.Route == "groq") || p.preferGroq("compare complexity") != (p.Route != "local") {
			t.Error(name)
		}
		if profileAllows(name, "restart_test_container") || profileAllows(name, "check_health") || profileAllows(name, "get_application_logs") != (name == investigator) {
			t.Error(name)
		}
	}
	if profileFor("custom").preferGroq("review") {
		t.Fatal("custom routing")
	}
}
