# Graph Report - wt-rel  (2026-12-08)

## Corpus Check
- 586 files · ~991,682 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 9006 nodes · 38333 edges · 264 communities (230 shown, 34 thin omitted)
- Extraction: 79% EXTRACTED · 21% INFERRED · 0% AMBIGUOUS · INFERRED: 7987 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `596df60d`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- chunkText
- main
- API
- net/http.Request
- bxNew
- mind.js
- newFixture
- .health
- Credentials
- newFix
- AppDelegate
- sprintf
- chat.js
- Mind
- BM25
- context.Context
- privacy_test.go
- String
- app.js
- .GetSettings
- smoke.py
- mac-check.sh
- logf
- .Chat
- .archLookup
- sharepoint.go
- Graph
- NativeExtractBridge
- main
- run
- .configPlanFor
- Service
- fix
- Strom user guide
- newRulesFix
- NativeChrome
- cloudStorageDir
- badRequest
- StromWebView
- pdfDoc
- testing.T
- .serveMCPOnce
- Fold
- invalidate
- mindFix
- Test
- io.Reader
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- fixture
- conn_parse.go
- SaveJSON
- ollama_launch_test.go
- watchHub
- finder.Service
- closeMenus
- checkReadable
- attach
- .actionsRun
- main.go
- Models
- onPane
- tools.js
- newHTTPServer
- MindAsk
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- .build
- onJobEvent
- afterReturnWriter
- .processFile
- errUnsupportedArchive
- extract_bounds_test.go
- h
- instance
- displayName
- treedata.js
- tags.go
- look.test.js
- Strom
- native.js
- MarshalBplist
- watch_test.go
- .do
- time.Time
- main
- ai.Privacy
- fwrite
- ref_node_assert
- pilot.js
- draw
- 19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native
- ContinuityImporter
- extractKind
- openUsage
- openRules
- Keychain
- Read
- New
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- Report
- api
- Settings
- finder/xattr_linux.go
- Changelog
- Runner
- TestPanickingLoopIsRecoveredAndLogged
- requireXattrs
- auth.test.js
- openDuplicates
- treecam.js
- Gardener
- Node
- session
- ollamaManager
- brJournal
- dirPoller
- ChatStep
- PullRegistry
- spacecam.test.js
- rename_mask.go
- undo.test.js
- os.FileInfo
- Settings
- StromNotifier
- time.Duration
- Building and releasing Strom
- 4. API contract (JSON)
- passageStore
- meaning.js
- FakeOllama
- parseTIFFExif
- bindPane
- organize.js
- build
- lint.test.js
- .webView
- instanceBackend
- platform.CopyControl
- CopyTreeCtl
- Dirs
- animTo
- run
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- kaDecoder
- claimDataFolder
- syncPlans
- ModelWarnings
- fakeFS
- Favorite
- Strom — reimplementation plan after the 1.1.2 review
- StagingJournal
- Strom privacy statement
- job
- sync_case_test.go
- connectEvents
- tools.go
- fatmerge/main.go
- archIndex
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- finder/service_test.go
- hold
- nativeBridge
- health.js
- live.js
- treeview.js
- sharepoint.js
- ref_node_fs
- t_mind_undo
- xmlValue
- Cocoa
- 8. Strom Mind
- storage.js
- t_mind_data
- nonTestAPI
- run
- pathGate
- platform/xattr_darwin.go
- cfbFile
- 20. v1.1 — Chat with your files (grounded answers with sources)
- refresh
- syncTree
- Security policy
- newBuildTree
- sharepoint_test.go
- Run
- openConnect
- workQueue
- NewSettings
- docs_screenshots.py
- net/url.Values
- main
- 10. v0.4 — "Polish & robustness"
- Agents (MCP)
- StromDev
- stromFSEvents
- sseWriter
- t_quarantine
- mindModelError
- sharepoint_url.go
- fmtSize
- .parseCMap
- ExitError
- usage-check.sh
- diag.js
- defaultsStore
- friendlyErr
- ChainError
- WriteError
- paths.test.js
- readError
- Path
- UnreadableError
- abortError
- TargetExistsError
- connections.js
- mergeClaudeConfig
- readShellHandshake
- ReadTags
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- connect.test.js
- runSearch
- sampleMSG
- mkicon.go
- os.File
- fileStore
- .decode
- os/exec.Cmd
- extractWith
- WriteAtomic
- PowerBridge
- Load
- spacecam.js
- TestE2EHandoverToApp
- clip.test.js
- mask.test.js
- tokendrag.test.js
- setView
- PowerState
- fakeOps
- cloud.test.js
- 22.1 Routes (user only: all four are in `p1DeniedRoutes`, 403 to agents; Tidy with tags adds no route)
- thumbState
- usageResult
- Mac test checklist (1.3.0 shell work)
- parseSavedSearch
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `Mind` - 453 edges
2. `API` - 431 edges
3. `newFixture()` - 193 edges
4. `main()` - 181 edges
5. `newFix()` - 169 edges
6. `writeJSON()` - 153 edges
7. `fail()` - 124 edges
8. `AppDelegate` - 110 edges
9. `Node` - 105 edges
10. `badRequest()` - 97 edges

## Surprising Connections (you probably didn't know these)
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `17.9 Accessibility & keyboard (quality pass)` --references--> `confirmDlg()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (264 total, 34 thin omitted)

### Community 0 - "chunkText"
Cohesion: 0.50
Nodes (5): breakPoint(), chunkText(), isSpaceByte(), overlapStart(), skipSpace()

### Community 1 - "main"
Cohesion: 0.03
Nodes (112): main(), a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), close_extra_tabs(), cmd() (+104 more)

### Community 2 - "API"
Cohesion: 0.03
Nodes (46): 12.4 Engine lifecycle and diagnostics (1.2.0, AD-4; `lifecycle.go`, `internal/fsapi/lifecycle.go`, `internal/safego`, `internal/fsapi/diagnostics_status.go`), agentPackEntry, API, branchEntry, Entry, entrySorter, finderState, infoResp (+38 more)

### Community 3 - "net/http.Request"
Cohesion: 0.05
Nodes (64): ConfigFileInfo, Extension, allow(), init(), decode(), decodeLimit(), fail(), method() (+56 more)

### Community 4 - "bxNew"
Cohesion: 0.03
Nodes (124): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), 3. Unfinished parts: finish or remove, brItem, bxExit, bxFix, bxRun, cfgFix, codeResp (+116 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (109): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), afterDataChange(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask() (+101 more)

### Community 6 - "newFixture"
Cohesion: 0.02
Nodes (203): arcEnt, MetaItem, metaResp, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp (+195 more)

### Community 7 - ".health"
Cohesion: 0.03
Nodes (58): RedactWriter, 12.2 Security — Apple best practices, 12.6 Strom health (1.3.0, PLAN E5; `internal/fsapi/health.go`, `web/static/health.js`), 12.7 Configuration export and import (1.3.0, PLAN E6; `internal/fsapi/config_io.go`, `web/static/health.js`), 12. Revised plan (supersedes parts of §10–§11), ChangeHook, CloseHook, DiagStore (+50 more)

### Community 8 - "Credentials"
Cohesion: 0.08
Nodes (31): 3. Security, authSetup, Credential, Credentials, credInfo, mcpRoute, GuardWith(), NewCredentials() (+23 more)

### Community 9 - "newFix"
Cohesion: 0.02
Nodes (180): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks() (+172 more)

### Community 10 - "AppDelegate"
Cohesion: 0.04
Nodes (9): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), 1.2.0 — Trust (security and architecture; small Swift changes), AppDelegate, .appVersion, .logPath, stopEngineProcess(), StromServerInfo, .current (+1 more)

### Community 11 - "sprintf"
Cohesion: 0.05
Nodes (32): 21.5 Proposal safety (internal/mind proposals, m_*.go), transferLabel(), plural(), jaccard(), nameOf(), edgeKey(), simThreshold(), PrivacyLabel() (+24 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Mind"
Cohesion: 0.03
Nodes (43): purgeProbe, mindState, init(), probeFile(), cloneProposal(), extFamily(), sizeClose(), versionParts() (+35 more)

### Community 14 - "BM25"
Cohesion: 0.07
Nodes (35): bm25Tokens(), formGroup(), plainLetters(), indexTerms(), sortHits(), QueryTerms(), DetectLang(), detectLang() (+27 more)

### Community 15 - "context.Context"
Cohesion: 0.03
Nodes (41): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest (+33 more)

### Community 16 - "privacy_test.go"
Cohesion: 0.18
Nodes (31): TestPrivacyHardLinkDoesNotLeak(), NewPrivacy(), newPrivacy(), osFS(), BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault() (+23 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.06
Nodes (62): api(), ApiError, appendMarked(), applyThumb(), canDropInto(), cfCard(), checkRestart(), clearNativeDrag() (+54 more)

### Community 19 - ".GetSettings"
Cohesion: 0.06
Nodes (20): decayWeight(), newAgg(), newLearnState(), underAny(), equalStrings(), ignored(), keepIn(), within() (+12 more)

### Community 20 - "smoke.py"
Cohesion: 0.06
Nodes (16): serve(), main(), notes_html(), Client, main(), report(), run(), self_contained() (+8 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (57): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+49 more)

### Community 22 - "logf"
Cohesion: 0.05
Nodes (38): 21.1 Tooling (scripts), 21.3 Content gates (internal/platform, internal/mind), 21.8 Verification and what moved to 1.2.0, 21.9 Strom Mind data controls (internal/mind/o_datacontrols.go, o_backup.go, internal/fsapi/mind_data.go), 21. v1.1.3 — Safety release (review of 1.1.2), TestEventLogRotation(), excludeFromBackup(), diskPath() (+30 more)

### Community 23 - ".Chat"
Cohesion: 0.04
Nodes (63): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), 21.7 Window (web/static), Chat history, Implementation notes, deviations and tests, Shared shapes, chatBody, agentChatAnswer(), extOf() (+55 more)

### Community 24 - ".archLookup"
Cohesion: 0.10
Nodes (14): archiveFormatOf(), errArchive(), parseArchivePath(), supportedArchive(), looksBinary(), RawContentType(), trimPartialRune(), ruleExtractFits() (+6 more)

### Community 25 - "sharepoint.go"
Cohesion: 0.14
Nodes (30): odPolicies, spCache, spLibrary, spResolveResp, spRoot, spState, decodeIniText(), decodeUTF16() (+22 more)

### Community 26 - "Graph"
Cohesion: 0.07
Nodes (23): meetingDay(), personID(), shortHash(), titleOverlap(), whenText(), firstNonEmpty(), normEmail(), normSubject() (+15 more)

### Community 27 - "NativeExtractBridge"
Cohesion: 0.15
Nodes (6): Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome, PageText

### Community 28 - "main"
Cohesion: 0.15
Nodes (22): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+14 more)

### Community 29 - "run"
Cohesion: 0.09
Nodes (45): actionsSub(), canPaste(), checkPasteboard(), commandList(), copyPathSub(), copyText(), ejectableVolume(), ejectTarget() (+37 more)

### Community 30 - ".configPlanFor"
Cohesion: 0.04
Nodes (54): ConfigFile, configImportReq, ConfigItem, configPlan, ConfigPreview, ConfigPrivacy, ConfigSection, configSource (+46 more)

### Community 31 - "Service"
Cohesion: 0.05
Nodes (43): AskQuery, AskVocabulary, ChatRequestSpec, GardenSummary, Hardware, healthCache, LoadPolicy, Meta (+35 more)

### Community 32 - "fix"
Cohesion: 0.06
Nodes (21): connEntities(), connEntity(), TestConnectionsGraph(), TestConnectionsPurgeOnForget(), testMail(), openOfKind(), safeSave(), TestM_RejectionSurvivesSafeSave() (+13 more)

### Community 33 - "Strom user guide"
Cohesion: 0.07
Nodes (27): 10. Automation, 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window (+19 more)

### Community 34 - "newRulesFix"
Cohesion: 0.08
Nodes (49): rulesFix, findResult(), TestFRuleCloudOnlyCompressExtract(), extractRule(), TestRulesExtractCancelled(), TestRulesExtractFreeSpace(), TestRulesExtractTotalLimit(), zipOfSize() (+41 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (13): FlippedView, .isFlipped, NativeChrome, Glass, liquid, off, vibrancy, .hasGlassView (+5 more)

### Community 36 - "cloudStorageDir"
Cohesion: 0.15
Nodes (17): 15.3 macOS integration, place, section, storageClassifier, storageIndex, syncRoot, cloudDisplayName(), cloudStorageDir() (+9 more)

### Community 37 - "badRequest"
Cohesion: 0.05
Nodes (56): brLeftError, brResult, bxBR, CollectItem, collectPreview, collectReq, jobReq, mindOps (+48 more)

### Community 38 - "StromWebView"
Cohesion: 0.07
Nodes (5): 14. v0.5 — Native macOS app (Swift shell), FileDragSource, StromWebView, .pendingDragPaths, Trackpad

### Community 39 - "pdfDoc"
Cohesion: 0.10
Nodes (22): applyDifferences(), ascii85Decode(), dictInt(), dictValue(), glyphRune(), headerInt(), isDelim(), pdfFilters() (+14 more)

### Community 40 - "testing.T"
Cohesion: 0.02
Nodes (190): bxSSE, mcpFixture, sseFrame, streamingOllama, TestStopExternalNeverKillsByNameB11(), TestRedact(), darwinSvc(), probeHome() (+182 more)

### Community 41 - ".serveMCPOnce"
Cohesion: 0.08
Nodes (25): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpScope, foldCaseStat(), TestMCPScopePackFolderByIdentity(), TestChatMCPScope(), TestAgentAnswersCarryNoHiddenCounts(), init() (+17 more)

### Community 42 - "Fold"
Cohesion: 0.04
Nodes (62): meaningHit, meaningResp, allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte() (+54 more)

### Community 43 - "invalidate"
Cohesion: 0.15
Nodes (34): now(), applyQuery(), branchBy(), fileOnto(), fire(), forget(), invalidate(), kinOf() (+26 more)

### Community 44 - "mindFix"
Cohesion: 0.24
Nodes (7): mindFix, ForDir(), hitOf(), newMeaningFix(), TestMeaningLinkUndo(), TestMeaningSearch(), TestMeaningSimilar()

### Community 45 - "Test"
Cohesion: 0.09
Nodes (9): crashTrash, fakePlatform, nonRestorable, nonTestPlatform, Options, refusingTrash, stuckTrash, Platform (+1 more)

### Community 46 - "io.Reader"
Cohesion: 0.18
Nodes (22): readCloser, readTagger, toolsCtxReader, attr(), docxXML(), drawingText(), extractDocx(), extractODF() (+14 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), fmtDate(), has(), hook(), openHistory(), doUndo(), load() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.06
Nodes (70): fakeServer, mindGarden, MindModels, recorded, staticPower, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions() (+62 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.12
Nodes (10): FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription, timeout, unavailable (+2 more)

### Community 51 - "fixture"
Cohesion: 0.04
Nodes (58): fixture, JobConflict, jobStart, JobView, searchResp, textResp, undoResp, newFFixture() (+50 more)

### Community 52 - "conn_parse.go"
Cohesion: 0.11
Nodes (40): connParse(), connParseBytes(), connParseFile(), filetime(), parseMSG(), calPerson(), cleanName(), dedupPeople() (+32 more)

### Community 53 - "SaveJSON"
Cohesion: 0.22
Nodes (18): BackupPath(), corruptCopies(), corruptKey(), decodeInto(), DropCopies(), globEscape(), LoadJSON(), Remove() (+10 more)

### Community 54 - "ollama_launch_test.go"
Cohesion: 0.18
Nodes (28): fakeLauncher, fakeProc, ollamaAt, OllamaStatus, freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart() (+20 more)

### Community 55 - "watchHub"
Cohesion: 0.22
Nodes (4): watchHub, watchInternal, watchPage, watchTunables()

### Community 56 - "finder.Service"
Cohesion: 0.10
Nodes (15): FavCandidate, FavDiag, Prefs, Snapshot, candidateNames(), classifyErr(), diagStatus(), errnoText() (+7 more)

### Community 57 - "closeMenus"
Cohesion: 0.29
Nodes (11): closeMenu(), closeMenus(), closeSub(), fillMenu(), menuKeydown(), openMoreMenu(), openSub(), pickMenuItem() (+3 more)

### Community 58 - "checkReadable"
Cohesion: 0.12
Nodes (15): cleanText(), DefaultMetadata(), extOf(), DefaultMetadata(), parseMdls(), readPlain(), TestParseMdls(), checkReadable() (+7 more)

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.10
Nodes (20): Action, actRun, bxActions, actArgBytes(), actExec(), actInterpreter(), actExisting(), actGitStatusArgv() (+12 more)

### Community 61 - "main.go"
Cohesion: 0.06
Nodes (54): exitErr, HTTPError, Runner, RejectedError, ArchivedObject, Dict, MutableData, Set (+46 more)

### Community 62 - "Models"
Cohesion: 0.09
Nodes (9): recModels, isSymlink(), flakyModels, holdEmbed, Models, nolist, offSwitch, realAllower (+1 more)

### Community 63 - "onPane"
Cohesion: 0.11
Nodes (39): activatePane(), applyDualLayout(), applyIconSize(), applySettings(), assignPaneIds(), cancelAddress(), closeTab(), collapseBreadcrumb() (+31 more)

### Community 64 - "tools.js"
Cohesion: 0.09
Nodes (51): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), btn(), closeModal(), commandGroup() (+43 more)

### Community 65 - "newHTTPServer"
Cohesion: 0.27
Nodes (7): routeMux, newHTTPServer(), newTestEngineAPI(), readEvents(), TestEngineShutdownWithOpenStream(), TestServerTimeoutsKeepEventStream(), waitLine()

### Community 66 - "MindAsk"
Cohesion: 0.08
Nodes (20): MindAsk(), TestAskConverterScopedVocabulary(), max64(), entityID(), renamedLocked(), dateOf(), newProvenance(), trimEntity() (+12 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - ".build"
Cohesion: 0.10
Nodes (4): experimental(), MainMenu, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.16
Nodes (21): cancelConflictJob(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs(), jobControl() (+13 more)

### Community 70 - "afterReturnWriter"
Cohesion: 0.12
Nodes (4): afterReturnWriter, mcpGuards, mcpIdemEntry, mcpRecorder

### Community 71 - ".processFile"
Cohesion: 0.06
Nodes (17): HealthUpgrade, containsStr(), isConnKind(), backoff(), embedInput(), extractUser(), nameHash(), dedupe() (+9 more)

### Community 72 - "errUnsupportedArchive"
Cohesion: 0.14
Nodes (15): bsdtarReader, capReader, bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), findBsdtar() (+7 more)

### Community 73 - "extract_bounds_test.go"
Cohesion: 0.24
Nodes (23): allocated(), buildPDF(), cmapPDF(), lowerTextLimit(), onePagePDF(), pdfStream(), rawLen(), TestOfficeTextIsBounded() (+15 more)

### Community 74 - "h"
Cohesion: 0.20
Nodes (33): copyText(), h(), maybe(), openAbout(), fill(), openSettings(), checkbox(), copyable() (+25 more)

### Community 75 - "instance"
Cohesion: 0.22
Nodes (15): free_port(), host_has_ollama(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart() (+7 more)

### Community 76 - "displayName"
Cohesion: 0.10
Nodes (33): addPins(), buildNav(), cloudShown(), currentPins(), deferNav(), displayName(), ejectVolume(), finderFavorites() (+25 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "tags.go"
Cohesion: 0.16
Nodes (27): Tag, orgSpec, orgStep, orgTagStep, tagsReq, tagsResp, tidyTagReq, FuzzBplist() (+19 more)

### Community 79 - "look.test.js"
Cohesion: 0.08
Nodes (11): assert, El, fs, INFO, page(), path, STATIC, test (+3 more)

### Community 80 - "Strom"
Cohesion: 0.13
Nodes (15): Contributing, Documentation, Experimental features, Features, Install, License, New in 1.3.0, Privacy (+7 more)

### Community 81 - "native.js"
Cohesion: 0.07
Nodes (16): 15.8 The shell in 1.3.0: Edit menu, menu validation, trackpad bridge, native services (AD-7), MenuCommand, call(), editable(), enabled(), importFromiPhone(), key(), menuState() (+8 more)

### Community 82 - "MarshalBplist"
Cohesion: 0.09
Nodes (35): KeyedArchiver, UID, URLString, aliasBplist(), TestBplistAliasedObjectsAreBounded(), TestBplistHugeDictCountDoesNotPanic(), TestBplistSharedRefsStillParse(), encCount() (+27 more)

### Community 83 - "watch_test.go"
Cohesion: 0.17
Nodes (19): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchActivity() (+11 more)

### Community 84 - ".do"
Cohesion: 0.13
Nodes (29): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, TestAgentProposeKeepsToItsShareOfTheInbox(), agentProposals(), renameHiddenEntity() (+21 more)

### Community 85 - "time.Time"
Cohesion: 0.05
Nodes (34): parentEntry, ShellPowerReport, testClock, fakeRun, actOutput, actShortcutsCache, evHub, handoverState (+26 more)

### Community 86 - "main"
Cohesion: 0.08
Nodes (31): privateConfigDir(), resolveConfigDir(), TestResolveConfigDir(), FinderNewWindowFunc, ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow() (+23 more)

### Community 87 - "ai.Privacy"
Cohesion: 0.12
Nodes (16): fileKey, folderID, match, privacyDoc, PrivacyInfo, privSnap, 21.2 Privacy evaluator and provider locality (internal/ai), hardLinkCap() (+8 more)

### Community 88 - "fwrite"
Cohesion: 0.16
Nodes (23): forceCrossDevice(), fread(), fwrite(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFCrossDeviceMoveVerifiesAndKeepsMtime(), TestFFailedCopyKeepsExistingTarget(), TestFFinderTrashFailureFallsBackToHomeTrash() (+15 more)

### Community 89 - "ref_node_assert"
Cohesion: 0.06
Nodes (18): assert, test, assert, plan, tagging, test, assert, test (+10 more)

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.15
Nodes (29): branchPoint(), capsule(), centre(), clamp(), content(), docIcon(), dot(), draw() (+21 more)

### Community 92 - "19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native"
Cohesion: 0.14
Nodes (14): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.18 Learned working folders (1.1.2, internal/mind/learn.go), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation (+6 more)

### Community 94 - "extractKind"
Cohesion: 0.13
Nodes (25): parseAllKinds(), extractConn(), icsSegments(), msgSegments(), vcfSegments(), TestParseICS(), collapseSpace(), emlBody() (+17 more)

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.24
Nodes (24): confirmDlg(), openRules(), actRow(), changed(), condRow(), confirmAllItems(), confirmDiscard(), ensureIphoneInbox() (+16 more)

### Community 97 - "Keychain"
Cohesion: 0.08
Nodes (16): FileKeys, Keychain, KeyStore, LogEntry, LogFilter, StdinRunner, TransLog, addCommand() (+8 more)

### Community 98 - "Read"
Cohesion: 0.15
Nodes (27): TestPrivateConfigPlainLaunchForwards(), TestShellModeHonoursStromConfig(), Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+19 more)

### Community 99 - "New"
Cohesion: 0.06
Nodes (54): 20.2 Passages and index, sameFiles(), TestPrivacyViewDamagedFile(), TestPrivacyViewDecidesByIdentity(), writeFile(), TestPrivacyFailClosedSurvivesRestart(), TestPrivacyFailsClosed(), TestPrivacyMissingFileUsesBackup() (+46 more)

### Community 100 - "main"
Cohesion: 0.16
Nodes (17): check(), main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned() (+9 more)

### Community 101 - "tree.js"
Cohesion: 0.08
Nodes (43): anchor(), applyShape(), branchAt(), carryClaim(), depth(), fileById(), fk(), flyBy() (+35 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.08
Nodes (26): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, 13. Quality bar for this run: "App Store-level quality, distributed directly", 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.5 Dock menu, global hotkey, Finder folder (+18 more)

### Community 103 - "Report"
Cohesion: 0.28
Nodes (5): key(), Report(), shortName(), entry, registry

### Community 104 - "api"
Cohesion: 0.16
Nodes (28): api(), entryIcon(), field(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash() (+20 more)

### Community 105 - "Settings"
Cohesion: 0.10
Nodes (22): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Schema (+14 more)

### Community 106 - "finder/xattr_linux.go"
Cohesion: 0.54
Nodes (7): getxattr(), lgetxattr(), mapWriteErr(), mapXattrErr(), pathAndName(), removexattr(), setxattr()

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "TestPanickingLoopIsRecoveredAndLogged"
Cohesion: 0.14
Nodes (14): addLocked(), clip(), Errors(), handle(), Note(), OnPanic(), Recover(), TestGroupWaitReportsWhatIsStillRunning() (+6 more)

### Community 110 - "requireXattrs"
Cohesion: 0.10
Nodes (43): TidyTag, TidyTagFile, TidyTagPlan, SetTagTestMode(), WriteTags(), TestTagsAPI(), planFile(), planTag() (+35 more)

### Community 111 - "auth.test.js"
Cohesion: 0.13
Nodes (9): assert, fs, path, read(), runPage(), STATIC, store(), test (+1 more)

### Community 112 - "openDuplicates"
Cohesion: 0.42
Nodes (9): openDuplicates(), chosen(), loadMeta(), worker(), newestOf(), relLoc(), render(), scan() (+1 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "Gardener"
Cohesion: 0.13
Nodes (10): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, gardenProblem(), GardenSchema() (+2 more)

### Community 115 - "Node"
Cohesion: 0.04
Nodes (63): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), 19.20 Local connections (1.3.0, internal/mind/conn_*.go), 22.3 Smart Folders from meaning or the tree (`smart_meaning.go`), OpObserver, RegisterOpObserver(), containsFold(), fileWhen(), firstEmail() (+55 more)

### Community 116 - "session"
Cohesion: 0.33
Nodes (3): resp, session, toolResult

### Community 117 - "ollamaManager"
Cohesion: 0.07
Nodes (14): noLauncher, OllamaInstall, OllamaLauncher, ollamaManager, OllamaProcess, sysProcess, SystemLauncher, isDefaultOllamaHost() (+6 more)

### Community 118 - "brJournal"
Cohesion: 0.10
Nodes (22): brJournal, brJournalHead, brPlan, brStep, brHolder(), brIno(), brKey(), brSteps() (+14 more)

### Community 119 - "dirPoller"
Cohesion: 0.06
Nodes (25): dirPoller, editWatcher, fseventsBatch, fseventsWatcher, inotifyBackend, kqueueBackend, pollBackend, pollSig (+17 more)

### Community 120 - "ChatStep"
Cohesion: 0.15
Nodes (7): ChatModels, ChatStep, extractModels, fakeChat, gateModels, histModels, testModels

### Community 121 - "PullRegistry"
Cohesion: 0.21
Nodes (6): pull, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "spacecam.test.js"
Cohesion: 0.10
Nodes (17): assert, fakeWindow(), fs, load(), nativeWindow(), path, STATIC, test (+9 more)

### Community 123 - "rename_mask.go"
Cohesion: 0.07
Nodes (46): jsNum, maskCtx, maskEntry, MaskOptions, maskResult, MaskRow, actTreeText(), formatDuration() (+38 more)

### Community 124 - "undo.test.js"
Cohesion: 0.22
Nodes (8): APP, assert, cut(), fs, page(), path, test, vm

### Community 125 - "os.FileInfo"
Cohesion: 0.03
Nodes (74): 16.4 Folder rules (backend engine + Tools UI), compiledRule, metaData, Rule, RuleAction, ruleBaseline, ruleChange, ruleCond (+66 more)

### Community 126 - "Settings"
Cohesion: 0.14
Nodes (13): settingKind, Settings, settingSpec, SettingsStore, normalizeImported(), checkUnknownValue(), effectiveSettings(), normalizeSetting() (+5 more)

### Community 127 - "StromNotifier"
Cohesion: 0.09
Nodes (5): 19.17 Native as built (v1.0, Swift shell), StromNotificationDelegate, StromNotifier, .supported, UserNotifications

### Community 128 - "time.Duration"
Cohesion: 0.07
Nodes (32): HardwareProbe, httpBase, Options, PowerProbe, TimeoutError, bxCmp, bxDup, cmpItem (+24 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "4. API contract (JSON)"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 131 - "passageStore"
Cohesion: 0.07
Nodes (20): TestChunkSegments(), normalizeSegments(), normalizeText(), isModelFailure(), ChunkSegments(), passageTexts(), quantize(), olderIndexCopy() (+12 more)

### Community 132 - "meaning.js"
Cohesion: 0.17
Nodes (24): command(), findSimilar(), h(), linked(), linkPair(), meaningSpec(), openJump(), go() (+16 more)

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 134 - "parseTIFFExif"
Cohesion: 0.31
Nodes (7): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated()

### Community 135 - "bindPane"
Cohesion: 0.13
Nodes (30): addRecent(), announce(), applyColumnWidths(), applyNav(), applyPreviewVisibility(), bindFilter(), bindPane(), emitSelection() (+22 more)

### Community 136 - "organize.js"
Cohesion: 0.06
Nodes (84): 22.5 Tidy with Finder tags (`organize_tags.go`), assert, test, createPage(), applyInfo(), applySymbols(), clearInfo(), layout() (+76 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "lint.test.js"
Cohesion: 0.14
Nodes (12): assert, codeOnly(), DIRS, findAll(), fs, lineOf(), pages, path (+4 more)

### Community 140 - "instanceBackend"
Cohesion: 0.15
Nodes (15): newFakeEngine(), newTokenEngine(), passages(), TestBackendPOSTAfterEngineMoved(), TestBackendPOSTBrokenAfterSendNotRepeated(), TestBackendRestartOnSamePortWithNewToken(), TestBackendTokenRefusedNoOtherEngine(), isAuthErr() (+7 more)

### Community 141 - "platform.CopyControl"
Cohesion: 0.14
Nodes (12): ctlReader, ctlItem(), writeZip(), writeZipCtl(), copyFile(), CopyTree(), copyTree(), CopyTreeReport() (+4 more)

### Community 142 - "CopyTreeCtl"
Cohesion: 0.13
Nodes (27): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), replaceResult, TestNoProcessStartOutsideExecx(), showBeside(), failedText(), stageNew(), TestCrossDeviceMoveChecks(), pathPresent() (+19 more)

### Community 143 - "Dirs"
Cohesion: 0.29
Nodes (5): Dirs, Default(), Resolve(), TestResolve(), TestSystemEndpoint()

### Community 144 - "animTo"
Cohesion: 0.19
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameTopic(), front() (+8 more)

### Community 145 - "run"
Cohesion: 0.09
Nodes (17): finderLikePlatform, TestCompare(), deviceOf(), finderCancelled(), renameIntoTrash(), volumeTrash(), finderTrash(), isDir() (+9 more)

### Community 146 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.18
Nodes (11): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+3 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "claimDataFolder"
Cohesion: 0.16
Nodes (16): Client, Instance, AcquireLock(), LockHeld(), LockOwner(), TestLockExclusiveAndReleased(), TestLockReleasedOnProcessExit(), claimDataFolder() (+8 more)

### Community 149 - "syncPlans"
Cohesion: 0.17
Nodes (12): SyncItem, syncPair, syncPlanResp, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep (+4 more)

### Community 150 - "ModelWarnings"
Cohesion: 0.33
Nodes (6): anthropicLifecycle, ModelWarning, anthropicStatus(), dateSuffix(), ModelWarnings(), TestModelWarnings()

### Community 151 - "fakeFS"
Cohesion: 0.10
Nodes (8): fakeFS, fakeInfo, fnode, fsOps, scopeCall, stallState, statCall, newStallState()

### Community 152 - "Favorite"
Cohesion: 0.16
Nodes (19): rawFavorite, finderResp, classify(), classifyAll(), field(), folderHint(), Favorite, iCloudDrivePath() (+11 more)

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.20
Nodes (10): 0. Status, 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections (moved into 1.3.0 on 2026-12-08), 1. Architecture decisions (AD), 2. Releases and work packages, 4. Extensions that fit the philosophy, 5. Owner decisions (+2 more)

### Community 154 - "StagingJournal"
Cohesion: 0.20
Nodes (12): IsStagingName(), OpenStagingJournal(), runCrashHelper(), TestCopyCrashLeavesNothingUnderFinalName(), TestStagedCopyFailureLeavesTheNameAlone(), TestStagingJournalRemovesCrashedMoveLeftover(), TestStagingJournalRemovesCrashLeftover(), writeSized() (+4 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics: Health report and export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 156 - "job"
Cohesion: 0.05
Nodes (59): fileKey, job, JobCounts, jobDecision, jobManager, JobResult, jobUndo, madeDir (+51 more)

### Community 157 - "sync_case_test.go"
Cohesion: 0.19
Nodes (20): aliasDir(), caseInsensitiveDir(), foldsCase(), assertNoSelfCopy(), checkSelfCopyRefused(), selfCopyTree(), TestCopyIntoItselfThroughACaseVariant(), TestCopyIntoItselfThroughAnAlias() (+12 more)

### Community 158 - "connectEvents"
Cohesion: 0.15
Nodes (15): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, connectEvents(), loadFinder() (+7 more)

### Community 159 - "tools.go"
Cohesion: 0.06
Nodes (58): maskVector, maskVectorMeta, isMissingRoute(), isNotFound(), withIdempotencyKey(), checkSchema(), TestHTTPBackendErrors(), TestSchemaValidate() (+50 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "archIndex"
Cohesion: 0.10
Nodes (16): archCache, archIndex, archNode, archRef, mtreeEntry, archVPath(), errTooManyEntries(), extractPerm() (+8 more)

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
Cohesion: 0.17
Nodes (13): bmWriter, BookmarkSpec, BuildBookmark(), fileURLPath(), ParseBookmark(), TestBookmarkCorrupt(), TestBookmarkRelativeURL(), TestBookmarkRoundtrip() (+5 more)

### Community 166 - "finder/service_test.go"
Cohesion: 0.16
Nodes (20): FixtureItem, Options, Runner, BuildFavoritesSFL(), fixtureFavorites(), TestParseFavorites(), seedSFL(), NewService() (+12 more)

### Community 167 - "hold"
Cohesion: 0.11
Nodes (26): ago(), bigIcon(), fillCard(), fillWhy(), fmtWhen(), focusTopic(), haptic(), hold() (+18 more)

### Community 168 - "nativeBridge"
Cohesion: 0.10
Nodes (8): holdPDF, nativeBridge, NativeJob, NativeResult, stagingState, sysLocaleCache, fakeNative, slowPDF

### Community 169 - "health.js"
Cohesion: 0.18
Nodes (24): applyLive(), badge(), boot(), configRows(), exportNow(), copyReport(), fmtBytes(), fmtUptime() (+16 more)

### Community 170 - "live.js"
Cohesion: 0.23
Nodes (9): clickAt(), laterSave(), narrowState(), note(), pilot(), send(), toPaths(), updateSave() (+1 more)

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 172 - "sharepoint.js"
Cohesion: 0.17
Nodes (19): boot(), copy(), decorate(), SP, libraryFor(), linkFor(), linkInfo(), load() (+11 more)

### Community 173 - "ref_node_fs"
Cohesion: 0.09
Nodes (17): assert, fs, path, STATIC, test, assert, BASE, fs (+9 more)

### Community 174 - "t_mind_undo"
Cohesion: 0.39
Nodes (6): 19.19 Search by meaning, Find Similar, links with undo, skip list (1.3.0: E1, E2, ⌘P, PLAN §3), t_mind_undo(), accept(), click(), wait(), why()

### Community 175 - "xmlValue"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 176 - "Cocoa"
Cohesion: 0.12
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, PageMenuState, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 177 - "8. Strom Mind"
Cohesion: 0.14
Nodes (14): 8. Strom Mind, Find Similar, Forget a folder, delete Strom Mind data, Learned working folders, Link and unlink, Mail, calendars, contacts and transcripts (Connections), Meaning in the sidebar, Privacy per folder (+6 more)

### Community 178 - "storage.js"
Cohesion: 0.19
Nodes (21): 15.7 Where your files are (1.3.0: storage marks), ariaPart(), badgeHtml(), chipInfo(), closeLegend(), commonKind(), decorateNav(), explain() (+13 more)

### Community 180 - "nonTestAPI"
Cohesion: 0.26
Nodes (10): fakeCall, fakeRunner, appleScriptString(), nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable() (+2 more)

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 183 - "platform/xattr_darwin.go"
Cohesion: 0.27
Nodes (7): bytePtr(), getXattrRaw(), listXattrRaw(), setXattrRaw(), listXattrRaw(), splitNames(), TestSplitNames()

### Community 185 - "cfbFile"
Cohesion: 0.14
Nodes (16): openCFB(), trimNUL(), utf16LE(), utf16Name(), charsetReader(), consume(), cp1252Rune(), decodeCharset() (+8 more)

### Community 186 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.14
Nodes (14): 20.1 Full-text extraction (internal/mind/extract*), 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), 20. v1.1 — Chat with your files (grounded answers with sources) (+6 more)

### Community 187 - "refresh"
Cohesion: 0.17
Nodes (30): 19.16 Frontend as built (v1.0, web UI), afterMutation(), closeResultView(), commitRename(), compressSelection(), createNew(), dirname(), duplicateSelection() (+22 more)

### Community 188 - "syncTree"
Cohesion: 0.14
Nodes (21): afterUndo(), ancestors(), cancelRename(), collapseNode(), currentArea(), cycleArea(), directChild(), editAddress() (+13 more)

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "newBuildTree"
Cohesion: 0.22
Nodes (13): copyFile(), needBash(), newBuildTree(), pyQuote(), readOr(), releaseGate(), shQuote(), TestBuildLogStaysInDist() (+5 more)

### Community 191 - "sharepoint_test.go"
Cohesion: 0.19
Nodes (13): spHome, oneDriveSettingsDirs(), readOneDriveSettings(), iniLine(), libByPath(), newSPHome(), TestReadOneDriveSettings(), TestReadOneDriveSettingsBounds() (+5 more)

### Community 192 - "Run"
Cohesion: 0.08
Nodes (31): Result, Spec, serveDetached(), buildEnv(), Command(), Find(), find(), isExecutable() (+23 more)

### Community 193 - "openConnect"
Cohesion: 0.47
Nodes (9): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), rememberServer(), saveRecentServers() (+1 more)

### Community 194 - "workQueue"
Cohesion: 0.12
Nodes (6): rootOffline(), rootReachable(), newWorkQueue(), QueueStatus, Status, workQueue

### Community 195 - "NewSettings"
Cohesion: 0.29
Nodes (12): serverURLWithoutPassword(), validateRecentServersSetting(), TestSettingsDefaultsLoadSurvivesUnreadableCharacters(), TestSettingsRefuseTextAPlistCannotCarry(), NewSettings(), NewSettingsStore(), fakeDefaults(), fmtJSON() (+4 more)

### Community 196 - "docs_screenshots.py"
Cohesion: 0.19
Nodes (6): make_home(), office(), pdf(), png(), sized(), text()

### Community 197 - "net/url.Values"
Cohesion: 0.19
Nodes (7): idempotencyKey(), TestBackendResponseCap(), startSession(), NewServer(), Backend, fakeCall, fakeMind

### Community 198 - "main"
Cohesion: 0.28
Nodes (11): check(), main(), close_tools(), remote(), reset(), t_forged_chat_drop(), t_held_delete(), t_held_return() (+3 more)

### Community 199 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 207 - "sharepoint_url.go"
Cohesion: 0.16
Nodes (19): redirectTransport, spLink, cleanLinkText(), fromServerRelative(), isSharePointHost(), isTeamsHost(), lowerQuery(), parseSharePointLink() (+11 more)

### Community 208 - "fmtSize"
Cohesion: 0.13
Nodes (22): ariaLabel(), computeFolderSizes(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), markCutAll(), normTag() (+14 more)

### Community 209 - ".parseCMap"
Cohesion: 0.18
Nodes (10): asciiHex(), beInt(), cmapBlock(), cmapHex(), intBE(), isHex(), utf16BE(), bfrangeReader (+2 more)

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 213 - "defaultsStore"
Cohesion: 0.18
Nodes (10): defaultsError, defaultsStore, marshalPlistXML(), parsePlistXML(), plistFragment(), plistSanitize(), xmlChar(), defaultsWriteArgs() (+2 more)

### Community 217 - "paths.test.js"
Cohesion: 0.18
Nodes (8): assert, fs, page, path, sink(), STATIC, test, vm

### Community 219 - "Path"
Cohesion: 0.17
Nodes (7): base_config(), make_chat_fixture(), make_docx(), make_fixture(), make_text_pdf(), make_xlsx(), _zip()

### Community 223 - "connections.js"
Cohesion: 0.30
Nodes (15): barExtra(), call(), chip(), countsText(), h(), monthGroups(), monthKeyOf(), openMeetings() (+7 more)

### Community 224 - "mergeClaudeConfig"
Cohesion: 0.20
Nodes (10): jsonMember, detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), objectMembers(), splitLines() (+2 more)

### Community 225 - "readShellHandshake"
Cohesion: 0.25
Nodes (5): validCap(), validSecret(), TestReadLineLimits(), readLine(), readShellHandshake()

### Community 226 - "ReadTags"
Cohesion: 0.35
Nodes (14): TestReadTagsRefusesOversizedAttribute(), TestReadWriteTags(), xattrDir(), ChangeTags(), nameBytes(), sharedNameBplist(), TestDecodeTagsOutputIsBoundedByInput(), TestTagsDoNotFollowSymlinks() (+6 more)

### Community 230 - "connect.test.js"
Cohesion: 0.20
Nodes (9): assert, fs, page, path, saved, sink(), stored, test (+1 more)

### Community 231 - "runSearch"
Cohesion: 0.20
Nodes (12): 17.12 Frontend as built (v0.8, web UI), goBack(), goForward(), histGo(), listRequest(), renderAskMode(), renderScope(), runSearch() (+4 more)

### Community 232 - "sampleMSG"
Cohesion: 0.19
Nodes (14): FuzzConnParse(), decompressRTF(), buildCFB(), fixedProps(), hex4(), lzfuLiterals(), propStream(), sampleMSG() (+6 more)

### Community 233 - "mkicon.go"
Cohesion: 0.48
Nodes (5): main(), render(), roundRect(), shade(), rgba

### Community 234 - "os.File"
Cohesion: 0.20
Nodes (4): TestLogWriterRotation(), OpenLog(), openRegular(), openLogger()

### Community 235 - "fileStore"
Cohesion: 0.21
Nodes (5): fileStore, copyFile(), indent(), keepBackup(), Save()

### Community 237 - "os/exec.Cmd"
Cohesion: 0.20
Nodes (7): qlState, ProcessGroup(), headlessStarter(), keepPipe(), Main(), Config, mcpProc

### Community 239 - "extractWith"
Cohesion: 0.33
Nodes (11): extractWith(), runGoExtractor(), segsLen(), extractT(), mustContain(), segText(), TestExtractEML(), TestExtractOffice() (+3 more)

### Community 240 - "WriteAtomic"
Cohesion: 0.29
Nodes (9): 12.1 Settings — Apple HIG, writeStreamAtomic(), syncDir(), WriteAtomic(), writeAtomic(), WriteStreamAtomic(), pruneCorrupt(), Quarantine() (+1 more)

### Community 241 - "PowerBridge"
Cohesion: 0.22
Nodes (3): Foundation, PowerBridge, PDFKit

### Community 243 - "Load"
Cohesion: 0.44
Nodes (9): cleanTemps(), errText(), Load(), loadBackup(), loadMissing(), parse(), Peek(), readSmall() (+1 more)

### Community 244 - "spacecam.js"
Cohesion: 0.33
Nodes (10): cleanGesture(), finite(), gesture(), handler(), haptic(), needsPinch(), post(), setActive() (+2 more)

### Community 245 - "TestE2EHandoverToApp"
Cohesion: 0.44
Nodes (10): e2eEnv(), startMCP(), stromBinary(), TestE2EAgainstRunningServer(), TestE2EStartsHeadlessServer(), testHome(), pidAlive(), TestE2EHandoverToApp() (+2 more)

### Community 246 - "clip.test.js"
Cohesion: 0.20
Nodes (7): app, assert, fs, glass, path, STATIC, test

### Community 247 - "mask.test.js"
Cohesion: 0.20
Nodes (8): assert, fs, page, path, sink(), test, { vectors }, vm

### Community 248 - "tokendrag.test.js"
Cohesion: 0.20
Nodes (7): app, assert, css, fs, path, STATIC, test

### Community 249 - "setView"
Cohesion: 0.31
Nodes (10): classicList(), endMorph(), listRects(), markDone(), morphToList(), morphToTree(), nextTip(), refreshTip() (+2 more)

### Community 251 - "PowerState"
Cohesion: 0.42
Nodes (4): PowerState, SystemPower, ParsePower(), runOut()

### Community 252 - "fakeOps"
Cohesion: 0.28
Nodes (3): fakeOps, FileOps, Options

### Community 254 - "cloud.test.js"
Cohesion: 0.25
Nodes (8): assert, fs, loadIcons(), path, read(), STATIC, test, vm

### Community 255 - "22.1 Routes (user only: all four are in `p1DeniedRoutes`, 403 to agents; Tidy with tags adds no route)"
Cohesion: 0.32
Nodes (5): 22.1 Routes (user only: all four are in `p1DeniedRoutes`, 403 to agents; Tidy with tags adds no route), 22.2 The organize job, 22.4 Page, 22. v1.3.0 — Organize: Collect, Tidy Folder, topic tags, Smart Folders from meaning, TopicRef

### Community 256 - "thumbState"
Cohesion: 0.46
Nodes (3): thumbEntry, thumbFlight, thumbState

### Community 257 - "usageResult"
Cohesion: 0.39
Nodes (5): UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 258 - "Mac test checklist (1.3.0 shell work)"
Cohesion: 0.29
Nodes (7): 1. Menus and the Edit menu, 2. Trackpad in the Tree, 3. Full Disk Access, 4. Power service (AD-7), 5. Hardened runtime and signatures (not changed in the build script; try by hand), 6. Tidy Folder with tags on cloud-only files (DESIGN §22.5), Mac test checklist (1.3.0 shell work)

### Community 259 - "parseSavedSearch"
Cohesion: 0.33
Nodes (6): savedSearch, TestFSavedSearchOptionInjection(), existingScopes(), fileURLToPath(), parseSavedSearch(), TestParseSavedSearch()

## Knowledge Gaps
- **32 isolated node(s):** `.appVersion`, `.logPath`, `.current`, `UserNotifications`, `.supported` (+27 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 1014 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **34 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Mind` connect `Mind` to `time.Duration`, `API`, `net/http.Request`, `passageStore`, `sprintf`, `.GetSettings`, `logf`, `.Chat`, `Graph`, `job`, `Service`, `fix`, `nativeBridge`, `.serveMCPOnce`, `Fold`, `mindFix`, `mustSettings`, `main.go`, `Models`, `MindAsk`, `workQueue`, `.processFile`, `time.Time`, `New`, `Gardener`, `Node`, `fakeOps`, `22.1 Routes (user only: all four are in `p1DeniedRoutes`, 403 to agents; Tidy with tags adds no route)`?**
  _High betweenness centrality (0.096) - this node is a cross-community bridge._
- **What connects `.appVersion`, `.logPath`, `.current` to the rest of the system?**
  _32 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.03012422360248447 - nodes in this community are weakly interconnected._
- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `Strom — Explorer-style file manager for macOS`, `.serveMCPOnce`, `t_mind_undo`, `Node`, `refresh`, `Service`, `StromNotifier`?**
  _High betweenness centrality (0.090) - this node is a cross-community bridge._
- **Should `API` be split into smaller, more focused modules?**
  _Cohesion score 0.028537735849056604 - nodes in this community are weakly interconnected._
- **Why does `API` connect `API` to `net/http.Request`, `bxNew`, `.health`, `CopyTreeCtl`, `Dirs`, `syncPlans`, `.archLookup`, `sharepoint.go`, `job`, `.configPlanFor`, `cloudStorageDir`, `badRequest`, `testing.T`, `.serveMCPOnce`, `Test`, `fixture`, `watchHub`, `.actionsRun`, `main.go`, `Models`, `sharepoint_test.go`, `newHTTPServer`, `tags.go`, `time.Time`, `brJournal`, `os.FileInfo`, `Settings`?**
  _High betweenness centrality (0.083) - this node is a cross-community bridge._
- **Should `net/http.Request` be split into smaller, more focused modules?**
  _Cohesion score 0.05043616177636796 - nodes in this community are weakly interconnected._