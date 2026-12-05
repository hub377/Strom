# Graph Report - wt-next3  (2026-12-05)

## Corpus Check
- 377 files · ~671,482 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6576 nodes · 23786 edges · 262 communities (200 shown, 62 thin omitted)
- Extraction: 81% EXTRACTED · 19% INFERRED · 0% AMBIGUOUS · INFERRED: 4638 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `0c600643`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- main.go
- main
- API
- net/http.Request
- bxNew
- mind.js
- newFixture
- platform.go
- go_pkg_strings
- newFix
- AppDelegate
- .GetSettings
- chat.js
- Mind
- job
- Usage
- .emit
- String
- app.js
- entrySorter
- smoke.py
- mac-check.sh
- passageStore
- .Chat
- Node
- tools.go
- Graph
- NativeExtractBridge
- main
- refresh
- SetXattr
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- os.FileInfo
- badRequest
- StromWebView
- ExtractPDFBytes
- testing.T
- mcp_filter.go
- Fold
- invalidate
- .diagnosticsExport
- Test
- extract_office.go
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbFromReader
- docs_screenshots.py
- open_chat
- auth.go
- Service
- sortedKeys
- StromNotifier
- attach
- .actionsRun
- buildNav
- context.Context
- updateChrome
- tools.js
- ollama_launch_test.go
- 21. v1.1.3 — Safety release (review of 1.1.2)
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- Gardener
- ollamaManager
- net/url.Values
- renderList
- h
- normalizeSmart
- run
- treedata.js
- Tag
- look.test.js
- Strom
- native.js
- bplist.go
- watch_test.go
- TestReadGateEverySiteDataless
- time.Time
- main
- privacy_test.go
- MovePathCtl
- ref_node_assert
- pilot.js
- draw
- go_pkg_errors
- ContinuityImporter
- Segment
- openUsage
- openRules
- FileKeys
- Read
- mergeClaudeConfig
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- extract.go
- api
- ai/settings.go
- favorites.go
- Changelog
- Runner
- archIndex
- OllamaInstall
- fmtSize
- icon
- treecam.js
- onPane
- .MakePack
- NativePDF
- mcpProc
- extractWith
- CopyTreeCtl
- fakeFS
- PullRegistry
- bsdtarExtractCtx
- computeMask
- Client
- rulesEngine
- expandRuleTokensMeta
- fakeProc
- session
- Building and releasing Strom
- Cocoa
- cmpItem
- staticHandler
- FakeOllama
- parseTIFFExif
- previewEntry
- createPage
- build
- Privacy
- Pilot
- log.Logger
- NewTest
- archNode
- setDropTarget
- animTo
- 19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native
- ParsePlist
- kaDecoder
- fsapi/settings.go
- syncPlans
- auth.test.js
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- time.Duration
- Strom privacy statement
- El
- FavDiag
- PowerState
- t_mind_undo
- fatmerge/main.go
- mcpGuards
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- 10. Automation
- privacy.go
- SettingsStore
- theme.js
- live.js
- treeview.js
- NewSettings
- 8. Strom Mind
- JobView
- nonTestAPI
- privSnap
- watchHub
- mask.test.js
- metaData
- run
- LoadPolicy
- RegisterExtension
- TransLog
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- connectEvents
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- Security policy
- 20. v1.1 — Chat with your files (grounded answers with sources)
- usageResult
- 4. API contract (JSON)
- openConnect
- TrashResult
- .next
- 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp)
- xmlValue
- 10. v0.4 — "Polish & robustness"
- codedError
- Agents (MCP)
- StromDev
- stromFSEvents
- jsNum
- makeBigDir
- mdlsBatch
- redirectTransport
- plistFragment
- .undo
- TestForgetFolder
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- encoding/json.RawMessage
- WriteError
- pathGate
- readError
- 11. v0.5 — "Feels like part of macOS": system language + Finder setup
- UnreadableError
- abortError
- TargetExistsError
- 5. UI design
- .Status
- pickTree
- brResult
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 303 edges
2. `main()` - 182 edges
3. `Mind` - 170 edges
4. `writeJSON()` - 128 edges
5. `newFixture()` - 119 edges
6. `fail()` - 107 edges
7. `newFix()` - 90 edges
8. `AppDelegate` - 88 edges
9. `badRequest()` - 79 edges
10. `h()` - 76 edges

## Surprising Connections (you probably didn't know these)
- `3. Unfinished parts: finish or remove` --references--> `TestRoutesWithNoCaller()`  [INFERRED]
  docs/PLAN.md → internal/fsapi/contracts_test.go
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (262 total, 62 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.09
Nodes (14): exitErr, HTTPError, RejectedError, claudeResp, cmpReq, diagReq, pathResp, setResp (+6 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (93): main(), a11y(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), learn_days() (+85 more)

### Community 2 - "API"
Cohesion: 0.03
Nodes (62): API, branchEntry, Entry, FinderSavedSearch, finderState, infoResp, JobConflict, listResp (+54 more)

### Community 3 - "net/http.Request"
Cohesion: 0.08
Nodes (27): allow(), init(), decode(), decodeBulk(), decodeLimit(), fail(), method(), withErrCode() (+19 more)

### Community 4 - "bxNew"
Cohesion: 0.04
Nodes (67): bxActions, bxExit, bxFix, bxRun, Resolve(), TestResolve(), parseExtList(), TestActionsSelectFromStdout() (+59 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (108): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), afterDataChange(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask() (+100 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (105): arcEnt, errResp, qlState, searchResp, aiChatSpec(), TestAIAppleBridgeRoutes(), TestAISettingsRoute(), setBsdtarPath() (+97 more)

### Community 7 - "platform.go"
Cohesion: 0.14
Nodes (30): ckResult, createReq, httpError, License, opResp, opResult, pickRoots, place (+22 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.19
Nodes (14): jsonMember, linkReq, rootsResp, objectMembers(), isWordRune(), wordsOf(), sortScored(), badRequestError (+6 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (119): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks() (+111 more)

### Community 10 - "AppDelegate"
Cohesion: 0.05
Nodes (4): AppDelegate, .appVersion, .logPath, Info

### Community 11 - ".GetSettings"
Cohesion: 0.05
Nodes (21): 21.9 Strom Mind data controls (internal/mind/o_datacontrols.go, o_backup.go, internal/fsapi/mind_data.go), decayWeight(), nameHash(), newAgg(), underAny(), equalStrings(), stampFor(), ignored() (+13 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Mind"
Cohesion: 0.05
Nodes (33): mindState, transferLabel(), plural(), cloneProposal(), PrivacyLabel(), copyEdge(), mergeableNames(), TestM_MergeableNames() (+25 more)

### Community 14 - "job"
Cohesion: 0.05
Nodes (49): job, JobCounts, jobDecision, jobManager, JobResult, jobUndo, movePair, placeCtx (+41 more)

### Community 15 - "Usage"
Cohesion: 0.06
Nodes (20): Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest, ChatResponse (+12 more)

### Community 16 - ".emit"
Cohesion: 0.08
Nodes (5): NewBM25(), walkSkipped(), TestBM25(), PassageExtractable(), AttachmentInfo

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.05
Nodes (71): actionsSub(), api(), ApiError, applyThumb(), canPaste(), cfCard(), checkPasteboard(), checkRestart() (+63 more)

### Community 20 - "smoke.py"
Cohesion: 0.05
Nodes (23): serve(), main(), notes_html(), main(), report(), self_contained(), base_config(), check() (+15 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (54): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+46 more)

### Community 22 - "passageStore"
Cohesion: 0.04
Nodes (39): sortHits(), newGraph(), newWorkQueue(), newLearnState(), New(), runInitHooks(), excludeFromBackup(), newPassageStore() (+31 more)

### Community 23 - ".Chat"
Cohesion: 0.06
Nodes (39): Chat history, Shared shapes, chatBody, chatPrompt(), chatPromptFor(), cloneSources(), containsInt(), extractiveAnswer() (+31 more)

### Community 24 - "Node"
Cohesion: 0.04
Nodes (38): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), OpObserver, RegisterOpObserver(), containsFold(), cloneEvidence(), cloneNode(), ctxRank() (+30 more)

### Community 25 - "tools.go"
Cohesion: 0.08
Nodes (48): isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), TestSchemaValidate(), resourceErr(), resourceURI(), arr() (+40 more)

### Community 26 - "Graph"
Cohesion: 0.11
Nodes (10): jaccard(), edgeKey(), srcRank(), symmetric(), simThreshold(), Edge, EdgeChange, Graph (+2 more)

### Community 27 - "NativeExtractBridge"
Cohesion: 0.13
Nodes (9): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome (+1 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "refresh"
Cohesion: 0.14
Nodes (34): 19.16 Frontend as built (v1.0, web UI), afterMutation(), afterUndo(), cancelRename(), closeResultView(), commitRename(), compressSelection(), createNew() (+26 more)

### Community 30 - "SetXattr"
Cohesion: 0.35
Nodes (12): TestQA2QuarantineBsdtarAndOpen(), quarantineOf(), requireXattrs(), TestCopyMovePreserveXattrs(), TestExtractPropagatesQuarantine(), TestIndexExcludedFromTimeMachine(), ApplyQuarantine(), GetXattr() (+4 more)

### Community 31 - "Service"
Cohesion: 0.04
Nodes (36): AskQuery, AskVocabulary, Hardware, HardwareProbe, Meta, Options, PowerProbe, ProviderHealth (+28 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.12
Nodes (16): 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window, 2. Browsing (+8 more)

### Community 34 - "newRulesFix"
Cohesion: 0.11
Nodes (26): mindFix, rulesFix, findResult(), TestFRuleCloudOnlyCompressExtract(), TestFRuleCloudOnlyHandledAfterDownload(), TestCloudField(), cond(), newRulesFix() (+18 more)

### Community 35 - "NativeChrome"
Cohesion: 0.09
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "os.FileInfo"
Cohesion: 0.09
Nodes (28): brPlan, ruleSig, ruleWalkItem, actPermProblem(), actScriptBlocked(), cloudOnlyPath(), contentReadable(), pathContentReadable() (+20 more)

### Community 37 - "badRequest"
Cohesion: 0.05
Nodes (57): brItem, jobReq, maskEntry, MaskOptions, mindOps, RuleAction, ruleExec, RuleResult (+49 more)

### Community 38 - "StromWebView"
Cohesion: 0.11
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.11
Nodes (26): applyDifferences(), ascii85Decode(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune(), inflate() (+18 more)

### Community 40 - "testing.T"
Cohesion: 0.03
Nodes (133): bxSSE, codeResp, mcpFixture, sseFrame, streamingOllama, TestStopExternalNeverKillsByNameB11(), darwinSvc(), probeHome() (+125 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.10
Nodes (26): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpRoute, mcpScope, authorize(), credentialsOf(), writeScope(), TestChatMCPScope() (+18 more)

### Community 42 - "Fold"
Cohesion: 0.06
Nodes (46): bm25Tokens(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1() (+38 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - ".diagnosticsExport"
Cohesion: 0.08
Nodes (17): agentPackEntry, treeLearned, treeSlot, EnsurePrivateDir(), WriteFileAtomic(), clip(), diagClean(), init() (+9 more)

### Community 45 - "Test"
Cohesion: 0.09
Nodes (10): fakePlatform, nonRestorable, nonTestPlatform, Platform, Test, isDir(), start(), trashByRename() (+2 more)

### Community 46 - "extract_office.go"
Cohesion: 0.23
Nodes (19): readCloser, readTagger, toolsCtxReader, attr(), docxXML(), drawingText(), extractDocx(), extractODF() (+11 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), field(), fmtDate(), has(), hook(), openHistory(), doUndo() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.09
Nodes (50): fakeServer, recorded, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+42 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.11
Nodes (12): Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription, timeout (+4 more)

### Community 51 - "v08_test.go"
Cohesion: 0.08
Nodes (34): savedSearch, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp, TestFSavedSearchOptionInjection(), startOfDay() (+26 more)

### Community 52 - "thumbFromReader"
Cohesion: 0.22
Nodes (8): downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), thumbFromReader(), tiffOrientation()

### Community 53 - "docs_screenshots.py"
Cohesion: 0.18
Nodes (6): make_home(), office(), pdf(), png(), sized(), text()

### Community 54 - "open_chat"
Cohesion: 0.20
Nodes (19): ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), new_chat(), open_chat() (+11 more)

### Community 55 - "auth.go"
Cohesion: 0.11
Nodes (25): 3. Security, authSetup, Credential, Credentials, credInfo, credKey, Handshake, GuardWith() (+17 more)

### Community 56 - "Service"
Cohesion: 0.07
Nodes (16): Options, Prefs, Runner, Snapshot, FavoritesFile(), TestFavoritesFileFallback(), applyPrefsOverlay(), boolPref() (+8 more)

### Community 57 - "sortedKeys"
Cohesion: 0.07
Nodes (21): max64(), sortedKeys(), dateOf(), newProvenance(), trimEntity(), migrateSnapshot(), firstVis(), VirtualList (+13 more)

### Community 58 - "StromNotifier"
Cohesion: 0.16
Nodes (4): 19.17 Native as built (v1.0, Swift shell), StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.12
Nodes (19): Action, actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath() (+11 more)

### Community 61 - "buildNav"
Cohesion: 0.10
Nodes (29): ancestors(), buildNav(), collapseNode(), decorateHead(), deferNav(), directChild(), expandNode(), loadPlaces() (+21 more)

### Community 62 - "context.Context"
Cohesion: 0.04
Nodes (47): MindModels, ModelInfo, fakeRun, bxDup, dupFile, dupGroup, recModels, ExecRunner() (+39 more)

### Community 63 - "updateChrome"
Cohesion: 0.13
Nodes (31): activatePane(), applyDualLayout(), assignPaneIds(), cancelAddress(), closeTab(), commandList(), currentArea(), cycleArea() (+23 more)

### Community 64 - "tools.js"
Cohesion: 0.10
Nodes (41): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+33 more)

### Community 65 - "ollama_launch_test.go"
Cohesion: 0.22
Nodes (22): OllamaStatus, 1.0.1: Ollama auto-start, Stop Ollama, "Use AI models", freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart(), TestOllamaLazyStartOnConnectionRefused(), TestOllamaMindTrigger() (+14 more)

### Community 66 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.12
Nodes (12): 21.1 Tooling (scripts), 21.3 Content gates (internal/platform, internal/mind), 21.5 Proposal safety (internal/mind proposals, m_*.go), 21.6 File operations (internal/fsapi, internal/platform, internal/finder), 21.7 Window (web/static), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), 0. Status (+4 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.09
Nodes (6): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.16
Nodes (20): cancelConflictJob(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs(), jobControl() (+12 more)

### Community 70 - "Gardener"
Cohesion: 0.10
Nodes (13): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, mindGarden (+5 more)

### Community 71 - "ollamaManager"
Cohesion: 0.20
Nodes (5): ollamaManager, newOllamaManager(), ollamaHost(), TestOllamaHostAndAppLaunch(), isLoopbackURL()

### Community 72 - "net/url.Values"
Cohesion: 0.10
Nodes (15): textResp, fixture, headlessStarter(), idempotencyKey(), isConnErr(), Main(), startSession(), NewServer() (+7 more)

### Community 73 - "renderList"
Cohesion: 0.10
Nodes (32): addRecent(), announce(), applyColumnWidths(), applyNav(), collapseBreadcrumb(), fetchVisibleTags(), filterFn(), gridMetrics() (+24 more)

### Community 74 - "h"
Cohesion: 0.21
Nodes (31): copyText(), h(), maybe(), openAbout(), fill(), openSettings(), checkbox(), copyable() (+23 more)

### Community 75 - "normalizeSmart"
Cohesion: 0.16
Nodes (15): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable() (+7 more)

### Community 76 - "run"
Cohesion: 0.12
Nodes (35): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), displayName(), ejectableVolume(), ejectTarget() (+27 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "Tag"
Cohesion: 0.15
Nodes (24): finderResp, tagsReq, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir() (+16 more)

### Community 79 - "look.test.js"
Cohesion: 0.09
Nodes (14): assert, fs, path, STATIC, test, assert, fs, INFO (+6 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "bplist.go"
Cohesion: 0.16
Nodes (17): bpReader, Dict, Set, encCount(), encInt(), encString(), encUint(), IsBplist() (+9 more)

### Community 83 - "watch_test.go"
Cohesion: 0.18
Nodes (16): watchTest, TestWatchInternalSubscription(), changedFor(), countType(), newWatchTest(), TestWatchActivity(), TestWatchCap(), TestWatchClose() (+8 more)

### Community 84 - "TestReadGateEverySiteDataless"
Cohesion: 0.33
Nodes (11): extractOffice(), readLimited(), cleanText(), extOf(), readPlain(), checkReadable(), openRegular(), isUnreadable() (+3 more)

### Community 85 - "time.Time"
Cohesion: 0.06
Nodes (20): healthCache, LoadPolicy, testClock, actShortcutsCache, evHub, openTemps, stallMap, thumbEntry (+12 more)

### Community 86 - "main"
Cohesion: 0.11
Nodes (19): privateConfigDir(), resolveConfigDir(), TestResolveConfigDir(), Default(), Dirs, SecureAppSupport(), TestSecureAppSupport(), TestMain() (+11 more)

### Community 87 - "privacy_test.go"
Cohesion: 0.28
Nodes (17): fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104(), TestPrivacyConfiguredThroughSymlinkedPrefix(), TestPrivacyIdentityTieMostRestrictive(), TestPrivacyLevelCostBounded() (+9 more)

### Community 88 - "MovePathCtl"
Cohesion: 0.17
Nodes (18): TestCrossDeviceMoveChecks(), forceCrossDevice(), fread(), fwrite(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), TestFFinderTrashFailureFallsBackToHomeTrash() (+10 more)

### Community 89 - "ref_node_assert"
Cohesion: 0.10
Nodes (8): assert, test, assert, test, assert, test, assert, test

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.12
Nodes (34): branchPoint(), capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph() (+26 more)

### Community 92 - "go_pkg_errors"
Cohesion: 0.09
Nodes (19): ArchivedObject, MutableData, UUIDBytes, RuleMatch, RulePlanEntry, ruleTestResp, getxattr(), mapXattrErr() (+11 more)

### Community 94 - "Segment"
Cohesion: 0.21
Nodes (5): nativeBridge, NativeJob, NativeResult, Segment, fakeNative

### Community 95 - "openUsage"
Cohesion: 0.26
Nodes (20): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+12 more)

### Community 96 - "openRules"
Cohesion: 0.25
Nodes (23): openRules(), actRow(), changed(), condRow(), confirmDiscard(), ensureIphoneInbox(), load(), newFrom() (+15 more)

### Community 97 - "FileKeys"
Cohesion: 0.14
Nodes (7): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), TestKeychainCommands(), writeFileAtomic()

### Community 98 - "Read"
Cohesion: 0.15
Nodes (25): Client, Instance, TestPrivateConfigPlainLaunchForwards(), TestShellModeHonoursStromConfig(), Forward(), NewClient(), Path(), pidAlive() (+17 more)

### Community 99 - "mergeClaudeConfig"
Cohesion: 0.25
Nodes (8): detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), splitLines(), TestClaudeDesktopMergePreserves(), TestLineDiff()

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.13
Nodes (15): 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture (+7 more)

### Community 103 - "extract.go"
Cohesion: 0.12
Nodes (24): charsetReader(), collapseSpace(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16() (+16 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (26): api(), entryIcon(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash(), runVerify() (+18 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.22
Nodes (14): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+6 more)

### Community 106 - "favorites.go"
Cohesion: 0.21
Nodes (19): FixtureItem, rawFavorite, fileURLPath(), BuildFavoritesSFL(), classify(), classifyAll(), field(), folderHint() (+11 more)

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "archIndex"
Cohesion: 0.19
Nodes (9): archCache, archIndex, archRef, mtreeEntry, decodeCP437(), newArchIndex(), normalizeMemberName(), parseArchive() (+1 more)

### Community 110 - "OllamaInstall"
Cohesion: 0.14
Nodes (11): fakeLauncher, noLauncher, ollamaAt, OllamaInstall, OllamaLauncher, OllamaProcess, SystemLauncher, isDefaultOllamaHost() (+3 more)

### Community 111 - "fmtSize"
Cohesion: 0.27
Nodes (11): ariaLabel(), fmtSize(), isCut(), locLabel(), markCutAll(), rowHtml(), shownName(), sizeCell() (+3 more)

### Community 112 - "icon"
Cohesion: 0.16
Nodes (22): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+14 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "onPane"
Cohesion: 0.18
Nodes (21): applyIconSize(), applySettings(), bindFilter(), bindPane(), emitSelection(), entryOf(), moveFocusTo(), onDragStart() (+13 more)

### Community 115 - ".MakePack"
Cohesion: 0.08
Nodes (20): bg(), PackRequest, humanSize(), renderContextMD(), sanitizePackName(), uniqueDir(), uniqueName(), sprintfErr() (+12 more)

### Community 116 - "NativePDF"
Cohesion: 0.14
Nodes (7): Streamer, Implementation notes, deviations and tests, countOS, execOSText, fakeOS, NativePDF, OSText

### Community 118 - "extractWith"
Cohesion: 0.23
Nodes (15): extractWith(), runGoExtractor(), docxFixture(), extractT(), mustContain(), odfFixture(), pptxFixture(), segText() (+7 more)

### Community 119 - "CopyTreeCtl"
Cohesion: 0.23
Nodes (11): TestFCleanupFailedCopyKeepsExisting(), copyFile(), CopyTree(), copyTree(), CopyTreeCtl(), CopyTreeReport(), topExists(), unwrapAbort() (+3 more)

### Community 120 - "fakeFS"
Cohesion: 0.14
Nodes (3): fakeFS, fakeInfo, fnode

### Community 121 - "PullRegistry"
Cohesion: 0.14
Nodes (10): pull, PullProgress, PullRegistry, PullView, bsdtarReader, capReader, newPullRegistry(), pullErrMessage() (+2 more)

### Community 122 - "bsdtarExtractCtx"
Cohesion: 0.32
Nodes (7): bsdtarExtract(), bsdtarExtractCtx(), globEscape(), mtreeUnvis(), parseMtree(), TestParseMtree(), FuzzMtree()

### Community 123 - "computeMask"
Cohesion: 0.15
Nodes (15): maskResult, MaskRow, compileFind(), computeMask(), jsCased(), jsCaseIgnorable(), jsExpand(), jsFinalSigma() (+7 more)

### Community 125 - "rulesEngine"
Cohesion: 0.10
Nodes (19): compiledRule, Rule, ruleBaseline, ruleCond, RuleCondition, RuleLogEntry, ruleRunOut, rulesDoc (+11 more)

### Community 126 - "expandRuleTokensMeta"
Cohesion: 0.17
Nodes (16): maskCtx, formatDuration(), parseDurationValue(), applyMask(), maskMetaToken(), maskMetaValue(), maskSplitName(), maskToken() (+8 more)

### Community 127 - "fakeProc"
Cohesion: 0.15
Nodes (3): fakeProc, sysProcess, sysLocaleCache

### Community 128 - "session"
Cohesion: 0.09
Nodes (18): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix() (+10 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "Cocoa"
Cohesion: 0.17
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 131 - "cmpItem"
Cohesion: 0.27
Nodes (8): bxCmp, cmpItem, cmpState, buildSyncPlan(), syncDecide(), syncEntrySize(), compareDirs(), compareDirsEx()

### Community 132 - "staticHandler"
Cohesion: 0.14
Nodes (10): TestPageTokenNeedsLaunchKey(), contentType(), injectMeta(), noCache(), staticHandler(), TestFrameProtection(), TestInjectMeta(), TestStaticHandler() (+2 more)

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 134 - "parseTIFFExif"
Cohesion: 0.29
Nodes (8): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated(), TestExifReader()

### Community 135 - "previewEntry"
Cohesion: 0.16
Nodes (20): appendMarked(), applyPreviewVisibility(), folderIcon(), markPassageIn(), openPassage(), passageTermsRe(), previewCurrent(), previewEntry() (+12 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 140 - "log.Logger"
Cohesion: 0.12
Nodes (13): SetAppLogger(), TestSmartSaveListAndWalkRun(), SetLogger(), appExists(), launchDarwin(), pathPresent(), finderTrash(), TestFFinderTrashIsRestorable() (+5 more)

### Community 141 - "NewTest"
Cohesion: 0.16
Nodes (13): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+5 more)

### Community 142 - "archNode"
Cohesion: 0.13
Nodes (10): archNode, ctlReader, archVPath(), ctlItem(), extractPerm(), skipOnExtract(), skippable(), archParent() (+2 more)

### Community 143 - "setDropTarget"
Cohesion: 0.25
Nodes (15): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+7 more)

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native"
Cohesion: 0.14
Nodes (14): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.18 Learned working folders (1.1.2, internal/mind/learn.go), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation (+6 more)

### Community 146 - "ParsePlist"
Cohesion: 0.20
Nodes (14): KeyedArchiver, UID, URLString, TestParseFavoritesLegacyObjects(), FuzzKeyedArchive(), DecodeKeyedArchive(), NewKeyedArchiver(), sortedKeys() (+6 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "fsapi/settings.go"
Cohesion: 0.16
Nodes (11): settingKind, Settings, settingSpec, checkUnknownValue(), effectiveSettings(), normalizeSetting(), sameSettingValue(), SettingsDefaults() (+3 more)

### Community 149 - "syncPlans"
Cohesion: 0.18
Nodes (12): SyncItem, syncPair, syncPlanResp, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep (+4 more)

### Community 150 - "auth.test.js"
Cohesion: 0.14
Nodes (5): assert, fs, path, STATIC, test

### Community 151 - "iapi"
Cohesion: 0.19
Nodes (15): free_port(), host_has_ollama(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart() (+7 more)

### Community 152 - "LogWriter"
Cohesion: 0.16
Nodes (8): LogWriter, RedactWriter, TestLogWriterRotation(), TestRedact(), OpenLog(), Redact(), actReadCapped(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.18
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "time.Duration"
Cohesion: 0.08
Nodes (19): Anthropic, httpBase, Ollama, OpenAI, Provider, sseWriter, NewAnthropic(), TestChatStreamProviders() (+11 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "FavDiag"
Cohesion: 0.19
Nodes (9): FavCandidate, FavDiag, candidateNames(), classifyErr(), diagStatus(), errnoText(), readFavoritesFiles(), TestFCandidateNames() (+1 more)

### Community 158 - "PowerState"
Cohesion: 0.36
Nodes (5): PowerState, staticPower, SystemPower, ParsePower(), runOut()

### Community 159 - "t_mind_undo"
Cohesion: 0.19
Nodes (6): t_mind_data(), t_mind_undo(), accept(), click(), wait(), why()

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "mcpGuards"
Cohesion: 0.29
Nodes (3): mcpGuards, mcpIdemEntry, mcpRecorder

### Community 162 - "Contributing to Strom"
Cohesion: 0.29
Nodes (7): Before you open a pull request, Contributing to Strom, Getting started, License, Principles, Reporting bugs, Test data and examples

### Community 163 - "openRename"
Cohesion: 0.33
Nodes (10): openRename(), loadMeta(), paint(), render(), rowEl(), schedule(), showRenameErrors(), tokenBtn() (+2 more)

### Community 164 - "Experimental features"
Cohesion: 0.29
Nodes (7): Agents (MCP), Ask, context packs and the gardener, Build an experimental Strom, Chat with your files, Experimental features, Language models, Privacy levels with models

### Community 165 - "ParseBookmark"
Cohesion: 0.15
Nodes (13): bmWriter, BookmarkSpec, capBuffer, BuildBookmark(), ParseBookmark(), TestBookmarkCorrupt(), TestBookmarkRelativeURL(), TestBookmarkRoundtrip() (+5 more)

### Community 166 - "10. Automation"
Cohesion: 0.33
Nodes (6): 10. Automation, Actions, Apple Shortcuts, Folder rules, Links, Local API for scripts

### Community 167 - "privacy.go"
Cohesion: 0.24
Nodes (10): FolderLevel, fsOps, parentEntry, PrivacyInfo, NewPrivacy(), newPrivacy(), osFS(), splitComps() (+2 more)

### Community 168 - "SettingsStore"
Cohesion: 0.14
Nodes (5): defaultsError, defaultsStore, fileStore, SettingsStore, isDefaultsNotFound()

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 172 - "NewSettings"
Cohesion: 0.23
Nodes (12): FinderNewWindowFunc, ExpandPath(), NewSettings(), RegisterFinderNewWindow(), StartFolder(), defaultsWriteArgs(), NewSettingsStore(), fakeDefaults() (+4 more)

### Community 173 - "8. Strom Mind"
Cohesion: 0.29
Nodes (7): 8. Strom Mind, Forget a folder, delete Strom Mind data, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 174 - "JobView"
Cohesion: 0.23
Nodes (5): jobStart, JobView, msPtr(), finished(), fixture

### Community 175 - "nonTestAPI"
Cohesion: 0.26
Nodes (9): fakeCall, fakeRunner, nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable(), withVolumes() (+1 more)

### Community 176 - "privSnap"
Cohesion: 0.38
Nodes (5): folderID, match, privSnap, levelRank(), moreRestrictive()

### Community 177 - "watchHub"
Cohesion: 0.06
Nodes (25): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+17 more)

### Community 178 - "mask.test.js"
Cohesion: 0.18
Nodes (8): assert, fs, page, path, sink(), test, { vectors }, vm

### Community 180 - "metaData"
Cohesion: 0.21
Nodes (7): metaData, MetaItem, metaResp, ruleItem, readLocalMeta(), ruleNumMatch(), ruleStrMatch()

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "LoadPolicy"
Cohesion: 0.22
Nodes (3): alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 183 - "RegisterExtension"
Cohesion: 0.07
Nodes (24): ChangeHook, CloseHook, Extension, RegisterCloseHook(), RegisterExtension(), init(), init(), RegisterChangeHook() (+16 more)

### Community 185 - "TransLog"
Cohesion: 0.31
Nodes (6): LogEntry, LogFilter, TransLog, under(), TestTransLogForgetUnder(), NewTransLog()

### Community 186 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 187 - "connectEvents"
Cohesion: 0.12
Nodes (18): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, 17.12 Frontend as built (v0.8, web UI) (+10 more)

### Community 188 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.25
Nodes (8): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 191 - "usageResult"
Cohesion: 0.29
Nodes (7): usageCache, usageCacheEntry, UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 192 - "4. API contract (JSON)"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "TrashResult"
Cohesion: 0.39
Nodes (3): finderLikePlatform, TrashResult, TrashReporter

### Community 195 - ".next"
Cohesion: 0.32
Nodes (4): asciiHex(), isHex(), pdfLexer, pdfTok

### Community 196 - "20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp)"
Cohesion: 0.29
Nodes (7): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages`, Settings added to `ai-settings.json` (`GET/POST /api/mind/settings`)

### Community 197 - "xmlValue"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 198 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 199 - "codedError"
Cohesion: 0.19
Nodes (4): codedError, signalGroup(), signalGroup(), APIError

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 203 - "jsNum"
Cohesion: 0.33
Nodes (3): jsNum, jsNumberString(), TestJSNumberString()

### Community 204 - "makeBigDir"
Cohesion: 0.40
Nodes (5): BenchmarkPrivacyLevel5000(), BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 206 - "mdlsBatch"
Cohesion: 0.33
Nodes (6): mdlsBatch(), parseMdlsPlist(), plistNum(), plistStr(), runMdls(), splitPlists()

### Community 208 - "plistFragment"
Cohesion: 0.40
Nodes (6): marshalPlistXML(), parsePlistXML(), plistEscape(), plistFragment(), writePlistValue(), TestPlistRoundTrip()

### Community 210 - "TestForgetFolder"
Cohesion: 0.50
Nodes (5): sameFiles(), strp(), TestForgetFolder(), TestResetStoreDeletesEverythingButSettings(), userFiles()

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 215 - "encoding/json.RawMessage"
Cohesion: 0.09
Nodes (21): Schema, maskVector, maskVectorMeta, GardenSchema(), TestSchemaValidate(), contains(), extractJSONText(), F() (+13 more)

### Community 219 - "11. v0.5 — "Feels like part of macOS": system language + Finder setup"
Cohesion: 0.50
Nodes (4): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, Bookmark

### Community 223 - "5. UI design"
Cohesion: 0.50
Nodes (4): 5. UI design, Behaviour, Element IDs (contract for smoke tests — must exist), Keyboard map (Ctrl and ⌘ both accepted)

### Community 225 - "pickTree"
Cohesion: 0.67
Nodes (3): pickTree, treeFile, treePlace

## Knowledge Gaps
- **33 isolated node(s):** `fixture`, `.appVersion`, `.logPath`, `AVFoundation`, `Vision` (+28 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 887 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **62 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `Strom — Explorer-style file manager for macOS`, `mcp_filter.go`, `Node`, `StromNotifier`, `refresh`, `Service`?**
  _High betweenness centrality (0.134) - this node is a cross-community bridge._
- **What connects `fixture`, `.appVersion`, `.logPath` to the rest of the system?**
  _33 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.09229637801066372 - nodes in this community are weakly interconnected._
- **Why does `Strom — Explorer-style file manager for macOS` connect `Strom — Explorer-style file manager for macOS` to `4. API contract (JSON)`, `21. v1.1.3 — Safety release (review of 1.1.2)`, `17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility`, `10. v0.4 — "Polish & robustness"`, `11. v0.5 — "Feels like part of macOS": system language + Finder setup`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `README.md`, `auth.go`, `9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation`, `connectEvents`, `16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules`, `20. v1.1 — Chat with your files (grounded answers with sources)`, `5. UI design`?**
  _High betweenness centrality (0.102) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.030626927029804726 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `refresh` to `renderList`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `FakeOllama`?**
  _High betweenness centrality (0.102) - this node is a cross-community bridge._
- **Should `API` be split into smaller, more focused modules?**
  _Cohesion score 0.03045977011494253 - nodes in this community are weakly interconnected._