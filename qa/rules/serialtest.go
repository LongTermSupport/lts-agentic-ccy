package rules

import (
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// guardRefusedParallel is why a test whose file the comment-size guard refused the change on is
// still serial.
const guardRefusedParallel = "refused by the comment-size guard on the change, reported to the daemon owner " +
	"(claude-code-hooks-daemon#1159)"

// serialLauncherTests is the launcher tests that run alone, each by name with its reason.
var serialLauncherTests = map[string]string{
	"TestUsableRelativePath": "changes the process's working directory",

	"TestDisconnectDetachesTheNamedNetworkFromEveryContainerThatHasIt":                              guardRefusedParallel,
	"TestDisconnectRefusesWhatItMustAndLeavesTheSavedDefaultAlone":                                  guardRefusedParallel,
	"TestDisconnectNeverDetachesAContainersLastNetwork":                                             guardRefusedParallel,
	"TestDisconnectPickerAnswersAreReadStrictly":                                                    guardRefusedParallel,
	"TestDisconnectWithNoRunningContainerClearsWhatIsSavedOnlyWhenTheUserSaidSo":                    guardRefusedParallel,
	"TestConnectSavesTheDefaultAndSaysHowToUndoItAndNeverMistakesAnEngineFailureForAMissingNetwork": guardRefusedParallel,
	"TestConnectNeverJoinsASessionThatWasStartedWithoutANetwork":                                    guardRefusedParallel,
	"TestDisconnectClearsTheQuickLaunchNetworkOnlyWhenItNamesTheDetachedOne":                        guardRefusedParallel,
	"TestDisconnectRemovesOnlyThePairFromThisProjectsCcyRestoreRecords":                             guardRefusedParallel,
	"TestDisconnectWithAnUnreadableRecordFailsNamesItAndStillFixesTheReadableOne":                   guardRefusedParallel,
	"TestDisconnectWithNoNameAndTheEngineUnableToListContainersFailsAndKeepsTheDefault":             guardRefusedParallel,
	"TestDisconnectPassesTheQuickLaunchFrontsWordsOnAndNeverClaimsAForgetItFailed":                  guardRefusedParallel,
	"TestTheSummaryLoopAsksOneQuestionAtATimeAndShowsItAgain":                                       guardRefusedParallel,
	"TestATokenNotChosenLeavesTheSavedOne":                                                          guardRefusedParallel,
	"TestThePicksLeaveNothingSelectedAndAFailedStepEndsTheLaunch":                                   guardRefusedParallel,
	"TestQuickSummaryIsALoopAroundCcyTeams":                                                         guardRefusedParallel,
	"TestQuickSummaryATokenRenewedOrCreatedThereIsMadeAfterTheGitHubStep":                           guardRefusedParallel,
	"TestQuickTheLaunchMakesTheRecordedTokenAfterTheGitHubStep":                                     guardRefusedParallel,
}

// LauncherSerialTest keeps every test of the launcher package running beside the others.
var LauncherSerialTest = &analysis.Analyzer{
	Name: "project_launcher_serial_test",
	Doc: `project_launcher_serial_test flags a top-level test of internal/ccylaunch whose body does
not call t.Parallel. Its hundreds of tests each start processes; run one after another they were
the largest single cost of the gate.

A call inside a subtest or another function literal does not count.

Not caught: a test that calls t.Parallel and shares state outside the process.

How to fix: call t.Parallel first. A test that changes state the whole process shares is named in
serialLauncherTests (qa/rules/serialtest.go) with its reason.`,
	Run:        perPass(runLauncherSerialTest),
	ResultType: noResultType,
}

func runLauncherSerialTest(pass *analysis.Pass) {
	if !ownedBy(pass.Pkg.Path(), pkgs.ccylaunch) {
		return
	}
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isTopLevelTest(pass, fn) || serialLauncherTests[fn.Name.Name] != "" {
				continue
			}
			if !callsParallel(pass, fn.Body) {
				pass.Reportf(fn.Name.Pos(), "%s does not call t.Parallel", fn.Name.Name)
			}
		}
	}
}

// isTopLevelTest is whether fn is a test the testing package runs.
func isTopLevelTest(pass *analysis.Pass, fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
		return false
	}
	params := fn.Type.Params.List
	return len(params) == 1 && pass.TypesInfo.TypeOf(params[0].Type).String() == "*testing.T"
}

// callsParallel is whether one of the body's own statements calls (*testing.T).Parallel.
func callsParallel(pass *analysis.Pass, body *ast.BlockStmt) bool {
	for _, stmt := range body.List {
		expr, ok := stmt.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := expr.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		if f := calledFunc(pass, call); f != nil && f.Pkg() != nil && f.Pkg().Path() == "testing" && f.Name() == "Parallel" {
			return true
		}
	}
	return false
}
