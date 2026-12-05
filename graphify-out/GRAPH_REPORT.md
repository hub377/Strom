# Graph Report - agent-a67a5a3687ab3e435  (2026-12-05)

## Corpus Check
- 354 files · ~645,580 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6403 nodes · 22344 edges · 253 communities (187 shown, 66 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 4434 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `242eab4f`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- main.go
- main
- API
- net/http.Request
- testing.T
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
- New
- String
- app.js
- Entry
- smoke.py
- mac-check.sh
- passageStore
- .Chat
- Visible
- tools.go
- Node
- NativeExtractBridge
- main
- run
- go_pkg_errors
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- os.FileInfo
- badRequest
- StromWebView
- ExtractPDFBytes
- NewService
- mcp_filter.go
- Fold
- invalidate
- p1Agent
- run
- io.Reader
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbGet
- closeMenus
- open_chat
- watchHub
- Service
- .InScope
- StromNotifier
- attach
- actExec
- syncTree
- context.Context
- updateChrome
- tools.js
- ollama_launch_test.go
- sortedKeys
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- Server
- Gardener
- .emit
- net/url.Values
- renderList
- h
- normalizeSmart
- displayName
- treedata.js
- Tag
- look.test.js
- Strom
- native.js
- MarshalBplist
- watch_test.go
- Cocoa
- time.Time
- main
- privacy_test.go
- Prefs
- pilot.test.js
- pilot.js
- draw
- 19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native
- ContinuityImporter
- nativeBridge
- openUsage
- openRules
- FileKeys
- Read
- bindPane
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- extract.go
- api
- ai/settings.go
- New
- Changelog
- Runner
- fakeProc
- OllamaInstall
- fmtSize
- icon
- treecam.js
- toolSearch
- nonTestAPI
- JobView
- ollamaManager
- .planOnDemand
- self_contained
- NewServer
- PullRegistry
- session
- rename_mask.go
- requireXattrs
- rulesEngine
- 19.16 Frontend as built (v1.0, web UI)
- MovePath
- Building and releasing Strom
- mcpProc
- cmpItem
- fseventsWatcher
- FakeOllama
- parseTIFFExif
- previewEntry
- createPage
- build
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- Pilot
- rawFavorite
- dirPoller
- archIndex
- .set
- animTo
- mcp_api_test.go
- ParsePlist
- kaDecoder
- Settings
- syncPlans
- init
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- time.Duration
- Strom privacy statement
- El
- m_undo.go
- PowerState
- mcp/schema.go
- fatmerge/main.go
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- 10. Automation
- 20. v1.1 — Chat with your files (grounded answers with sources)
- usageResult
- theme.js
- live.js
- treeview.js
- .decode
- .Ask
- Pin
- maskCtx
- inotifyBackend
- 8. Strom Mind
- bxFix
- Rule
- metaData
- run
- watchBackend
- t_mind_undo
- 10. v0.4 — "Polish & robustness"
- kqueueBackend
- 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight
- sseWriter
- Security policy
- 4. API contract (JSON)
- LoadPolicy
- openConnect
- 11. v0.5 — "Feels like part of macOS": system language + Finder setup
- 5. UI design
- 8. v0.2 — Evolution (contract addendum)
- xmlValue
- Agents (MCP)
- StromDev
- stromFSEvents
- t_quarantine
- redirectTransport
- .undo
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- go_pkg_time
- WriteError
- readError
- UnreadableError
- abortError
- TargetExistsError
- .mkdirB
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 301 edges
2. `main()` - 182 edges
3. `Mind` - 145 edges
4. `writeJSON()` - 125 edges
5. `newFixture()` - 119 edges
6. `fail()` - 103 edges
7. `AppDelegate` - 88 edges
8. `newFix()` - 87 edges
9. `badRequest()` - 78 edges
10. `h()` - 76 edges

## Surprising Connections (you probably didn't know these)
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (253 total, 66 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.06
Nodes (18): RejectedError, brResult, bxBR, ckResult, cmpReq, diagReq, dupFile, errResp (+10 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (92): main(), a11y(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), learn_days() (+84 more)

### Community 2 - "API"
Cohesion: 0.04
Nodes (33): Action, agentPackEntry, API, finderState, Options, SysRunner, sysRunnerBox, treeLearned (+25 more)

### Community 3 - "net/http.Request"
Cohesion: 0.09
Nodes (22): mindState, allow(), init(), decode(), decodeLimit(), fail(), method(), writeErr() (+14 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (116): bxActions, bxRun, bxSSE, TestStopExternalNeverKillsByNameB11(), Resolve(), TestResolve(), parseExtList(), TestActionsSelectFromStdout() (+108 more)

### Community 5 - "mind.js"
Cohesion: 0.07
Nodes (102): addToClaudeDesktop(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask(), askSpec(), available() (+94 more)

### Community 6 - "newFixture"
Cohesion: 0.03
Nodes (112): arcEnt, aiChatSpec(), fakeOllama(), TestAIAppleBridgeRoutes(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes(), TestAIPrivacyAndLogRoutes(), TestAISettingsRoute() (+104 more)

### Community 7 - "platform.go"
Cohesion: 0.17
Nodes (26): createReq, httpError, License, opResp, opResult, pickRoots, place, section (+18 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.16
Nodes (21): jsonMember, linkReq, rootsResp, insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), objectMembers() (+13 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (112): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks(), TestChatModelCloudGatingAndHistory() (+104 more)

### Community 10 - "AppDelegate"
Cohesion: 0.05
Nodes (4): AppDelegate, .appVersion, .logPath, Info

### Community 11 - ".GetSettings"
Cohesion: 0.06
Nodes (17): decayWeight(), nameHash(), newAgg(), underAny(), equalStrings(), ignored(), keepIn(), mustJSON() (+9 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Mind"
Cohesion: 0.06
Nodes (25): containsStr(), jaccard(), cloneProposal(), PrivacyLabel(), copyEdge(), IsAgentSource(), outProposal(), SourceLabel() (+17 more)

### Community 14 - "job"
Cohesion: 0.04
Nodes (83): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), job, JobCounts, jobDecision, jobManager, jobReq, JobResult, jobUndo (+75 more)

### Community 15 - "Usage"
Cohesion: 0.04
Nodes (29): Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest, ChatResponse (+21 more)

### Community 16 - "New"
Cohesion: 0.08
Nodes (16): ChangeHook, New(), queryBool(), errArchive(), init(), isDataless(), RegisterChangeHook(), cloudOnlyPath() (+8 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.06
Nodes (62): addRecent(), applyThumb(), cancelConflictJob(), canDropInto(), cfCard(), clearNativeDrag(), closeConflict(), closeInfo() (+54 more)

### Community 19 - "Entry"
Cohesion: 0.08
Nodes (32): branchEntry, Entry, entrySorter, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher (+24 more)

### Community 20 - "smoke.py"
Cohesion: 0.05
Nodes (24): make_home(), office(), pdf(), png(), sized(), text(), serve(), main() (+16 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (51): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+43 more)

### Community 22 - "passageStore"
Cohesion: 0.06
Nodes (30): bm25Tokens(), NewBM25(), sortHits(), TestBM25(), TestChunkSegments(), ChunkSegments(), LocLabel(), cosineQ() (+22 more)

### Community 23 - ".Chat"
Cohesion: 0.06
Nodes (43): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), 21.7 Window (web/static), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages` (+35 more)

### Community 24 - "Visible"
Cohesion: 0.04
Nodes (37): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), OpObserver, RegisterOpObserver(), cloneEvidence(), ctxRank(), round3(), typeRank() (+29 more)

### Community 25 - "tools.go"
Cohesion: 0.15
Nodes (24): withIdempotencyKey(), resourceURI(), integer(), num(), asObject(), chatScopeArg(), compactPassages(), entityNames() (+16 more)

### Community 26 - "Node"
Cohesion: 0.06
Nodes (22): containsFold(), cloneNode(), nameOf(), aliasKey(), edgeKey(), srcRank(), symmetric(), extFamily() (+14 more)

### Community 27 - "NativeExtractBridge"
Cohesion: 0.13
Nodes (9): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome (+1 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "run"
Cohesion: 0.12
Nodes (54): 20.9 Frontend as built (1.1, web UI), afterMutation(), announce(), applyNav(), bindFilter(), cloudAction(), commitRename(), compressSelection() (+46 more)

### Community 30 - "go_pkg_errors"
Cohesion: 0.10
Nodes (20): ArchivedObject, Dict, MutableData, Set, UUIDBytes, getxattr(), mapXattrErr(), removexattr() (+12 more)

### Community 31 - "Service"
Cohesion: 0.05
Nodes (32): Hardware, healthCache, Meta, ProviderHealth, RecommendedModel, StaticProbe, step, SystemProbe (+24 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.12
Nodes (16): 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window, 2. Browsing (+8 more)

### Community 34 - "newRulesFix"
Cohesion: 0.05
Nodes (47): mindFix, rulesFix, sseFrame, streamingOllama, newChatFix(), newStreamingOllama(), readSSE(), TestChatCloudNeverGetsLocalPassages() (+39 more)

### Community 35 - "NativeChrome"
Cohesion: 0.09
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "os.FileInfo"
Cohesion: 0.11
Nodes (19): brPlan, actPermProblem(), actScriptBlocked(), statFlags(), statFlags(), contentReadable(), pathContentReadable(), ruleDateAdded() (+11 more)

### Community 37 - "badRequest"
Cohesion: 0.05
Nodes (50): brItem, CloseHook, Extension, mindOps, actPathsFromText(), badRequest(), decodeBulk(), errMessage() (+42 more)

### Community 38 - "StromWebView"
Cohesion: 0.11
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.08
Nodes (30): applyDifferences(), ascii85Decode(), asciiHex(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune() (+22 more)

### Community 40 - "NewService"
Cohesion: 0.14
Nodes (17): darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked(), NewService() (+9 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.11
Nodes (23): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpRoute, mcpScope, TestChatMCPScope(), init(), withMCPHeader(), LevelFromMap() (+15 more)

### Community 42 - "Fold"
Cohesion: 0.08
Nodes (34): HighlightTerms(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1() (+26 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "p1Agent"
Cohesion: 0.13
Nodes (15): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix() (+7 more)

### Community 45 - "run"
Cohesion: 0.08
Nodes (17): fakePlatform, finderLikePlatform, nonRestorable, TestCompare(), pathPresent(), finderTrash(), Platform, Test (+9 more)

### Community 46 - "io.Reader"
Cohesion: 0.17
Nodes (20): readCloser, readTagger, toolsCtxReader, attr(), docxXML(), drawingText(), extractDocx(), extractODF() (+12 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), fmtDate(), has(), hook(), openHistory(), doUndo(), load() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.08
Nodes (54): fakeServer, recorded, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+46 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.11
Nodes (12): Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription, timeout (+4 more)

### Community 51 - "v08_test.go"
Cohesion: 0.06
Nodes (39): MetaItem, metaResp, savedSearch, tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp (+31 more)

### Community 52 - "thumbGet"
Cohesion: 0.21
Nodes (15): downscale(), encodeThumb(), newRowConverter(), orient(), thumbDims(), decodeResp(), gradient(), TestJPEGOrientation() (+7 more)

### Community 53 - "closeMenus"
Cohesion: 0.11
Nodes (31): applyIconSize(), applySettings(), closeMenu(), closeMenus(), closeSub(), fillMenu(), finderPref(), menuKeydown() (+23 more)

### Community 54 - "open_chat"
Cohesion: 0.20
Nodes (19): ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), new_chat(), open_chat() (+11 more)

### Community 55 - "watchHub"
Cohesion: 0.20
Nodes (4): 15.2 Live refresh (backend + frontend, both modes), watchHub, watchInternal, watchPage

### Community 56 - "Service"
Cohesion: 0.07
Nodes (18): FavCandidate, FavDiag, Options, Runner, Snapshot, candidateNames(), classifyErr(), diagStatus() (+10 more)

### Community 57 - ".InScope"
Cohesion: 0.05
Nodes (24): 21.1 Tooling (scripts), 21.3 Content gates (internal/platform, internal/mind), 21.5 Proposal safety (internal/mind proposals, m_*.go), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), 0. Status, mergeableNames(), mergeKey() (+16 more)

### Community 58 - "StromNotifier"
Cohesion: 0.16
Nodes (4): 19.17 Native as built (v1.0, Swift shell), StromNotifier, .supported, UserNotifications

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - "actExec"
Cohesion: 0.17
Nodes (15): actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath(), actExisting() (+7 more)

### Community 61 - "syncTree"
Cohesion: 0.10
Nodes (28): ancestors(), collapseNode(), deferNav(), directChild(), expandNode(), loadWorkspaces(), markCurrent(), markQuickCurrent() (+20 more)

### Community 62 - "context.Context"
Cohesion: 0.04
Nodes (28): MindModels, ModelInfo, recModels, ExecRunner(), pathsOf(), ExecRunner(), mdlsBatch(), runMdls() (+20 more)

### Community 63 - "updateChrome"
Cohesion: 0.09
Nodes (47): 17.12 Frontend as built (v0.8, web UI), activatePane(), applyDualLayout(), assignPaneIds(), cancelAddress(), closeResultView(), closeTab(), collapseBreadcrumb() (+39 more)

### Community 64 - "tools.js"
Cohesion: 0.09
Nodes (45): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+37 more)

### Community 65 - "ollama_launch_test.go"
Cohesion: 0.18
Nodes (24): fakeLauncher, ollamaAt, OllamaStatus, freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart(), TestOllamaDetectMatrix() (+16 more)

### Community 66 - "sortedKeys"
Cohesion: 0.07
Nodes (21): 21.2 Privacy evaluator and provider locality (internal/ai), max64(), sortedKeys(), dateOf(), newProvenance(), trimEntity(), firstVis(), VirtualList (+13 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.09
Nodes (6): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Sparkle

### Community 69 - "Server"
Cohesion: 0.19
Nodes (8): uniquePaths(), decodeParams(), errf(), validID(), inMsg, outMsg, rpcError, Server

### Community 70 - "Gardener"
Cohesion: 0.12
Nodes (11): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, mindGarden (+3 more)

### Community 71 - ".emit"
Cohesion: 0.09
Nodes (4): bg(), QueueStatus, Status, workQueue

### Community 72 - "net/url.Values"
Cohesion: 0.07
Nodes (17): bsdtarReader, capBuffer, capReader, qlState, searchResp, textResp, fixture, syscallKillGroup() (+9 more)

### Community 73 - "renderList"
Cohesion: 0.21
Nodes (14): afterUndo(), applyColumnWidths(), cancelRename(), editAddress(), filterFn(), gridMetrics(), itemBox(), refreshUndo() (+6 more)

### Community 74 - "h"
Cohesion: 0.28
Nodes (26): copyText(), h(), openSettings(), checkbox(), copyable(), diagLines(), finderDefaultLabel(), finderWhy() (+18 more)

### Community 75 - "normalizeSmart"
Cohesion: 0.16
Nodes (15): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), TestSmartAndWorkspaceJSONStable() (+7 more)

### Community 76 - "displayName"
Cohesion: 0.20
Nodes (19): addPins(), buildNav(), currentPins(), displayName(), finderFavorites(), loadChildren(), loadPlaces(), mapFavorite() (+11 more)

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

### Community 82 - "MarshalBplist"
Cohesion: 0.15
Nodes (21): FixtureItem, URLString, encCount(), encInt(), encString(), encUint(), MarshalBplist(), minBytes() (+13 more)

### Community 83 - "watch_test.go"
Cohesion: 0.18
Nodes (16): watchTest, TestWatchInternalSubscription(), changedFor(), countType(), newWatchTest(), TestWatchActivity(), TestWatchCap(), TestWatchClose() (+8 more)

### Community 84 - "Cocoa"
Cohesion: 0.17
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 85 - "time.Time"
Cohesion: 0.04
Nodes (36): LoadPolicy, LogEntry, LogFilter, testClock, TransLog, fakeRun, actShortcutsCache, evHub (+28 more)

### Community 86 - "main"
Cohesion: 0.06
Nodes (31): FinderNewWindowFunc, Default(), Dirs, ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow(), SettingsDefaults() (+23 more)

### Community 87 - "privacy_test.go"
Cohesion: 0.05
Nodes (43): fakeFS, fakeInfo, fnode, folderID, FolderLevel, fsOps, match, parentEntry (+35 more)

### Community 88 - "Prefs"
Cohesion: 0.20
Nodes (11): Prefs, classify(), folderHint(), iCloudDrivePath(), applyPrefsOverlay(), boolPref(), DefaultPrefs(), NormalizePrefs() (+3 more)

### Community 89 - "pilot.test.js"
Cohesion: 0.10
Nodes (8): assert, test, assert, test, assert, test, assert, test

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.12
Nodes (34): branchPoint(), capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph() (+26 more)

### Community 92 - "19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native"
Cohesion: 0.14
Nodes (14): 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.18 Learned working folders (1.1.2, internal/mind/learn.go), 19.1 Data model (internal/mind), 19.2 Observation (what feeds the graph), 19.3 Understanding (inference pipeline, background, budgeted), 19.4 Proposals, learning, explanation (+6 more)

### Community 94 - "nativeBridge"
Cohesion: 0.33
Nodes (3): nativeBridge, NativeJob, NativeResult

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.26
Nodes (22): openRules(), actRow(), changed(), condRow(), confirmDiscard(), load(), newFrom(), opsFor() (+14 more)

### Community 97 - "FileKeys"
Cohesion: 0.17
Nodes (6): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), writeFileAtomic()

### Community 98 - "Read"
Cohesion: 0.19
Nodes (18): Client, Instance, Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+10 more)

### Community 99 - "bindPane"
Cohesion: 0.13
Nodes (27): actionsSub(), bindPane(), canPaste(), checkPasteboard(), copyPathSub(), ejectableVolume(), ejectTarget(), emitSelection() (+19 more)

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.15
Nodes (13): 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture (+5 more)

### Community 103 - "extract.go"
Cohesion: 0.06
Nodes (50): Streamer, Implementation notes, deviations and tests, charsetReader(), collapseSpace(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252() (+42 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (27): api(), entryIcon(), field(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash() (+19 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.20
Nodes (14): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+6 more)

### Community 106 - "New"
Cohesion: 0.06
Nodes (27): bxFix, writeFileAtomicMode(), newGraph(), newWorkQueue(), newLearnState(), New(), TestEventLogRotation(), TestVectorsFileFormat() (+19 more)

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "fakeProc"
Cohesion: 0.15
Nodes (3): fakeProc, sysProcess, sysLocaleCache

### Community 110 - "OllamaInstall"
Cohesion: 0.20
Nodes (6): noLauncher, OllamaInstall, OllamaProcess, SystemLauncher, isDefaultOllamaHost(), serveDetached()

### Community 111 - "fmtSize"
Cohesion: 0.13
Nodes (21): ariaLabel(), computeFolderSizes(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), normTag(), paintTags() (+13 more)

### Community 112 - "icon"
Cohesion: 0.18
Nodes (21): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+13 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "toolSearch"
Cohesion: 0.25
Nodes (13): isMissingRoute(), isNotFound(), TestHTTPBackendErrors(), resourceErr(), allPaths(), fileFrom(), filesIn(), getScope() (+5 more)

### Community 115 - "nonTestAPI"
Cohesion: 0.26
Nodes (9): fakeCall, fakeRunner, nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable(), withVolumes() (+1 more)

### Community 116 - "JobView"
Cohesion: 0.23
Nodes (5): JobConflict, jobStart, JobView, finished(), fixture

### Community 117 - "ollamaManager"
Cohesion: 0.18
Nodes (6): OllamaLauncher, ollamaManager, newOllamaManager(), NoOllamaLauncher(), ollamaHost(), isLoopbackURL()

### Community 118 - ".planOnDemand"
Cohesion: 0.18
Nodes (6): commonDir(), countUnder(), walkSkipped(), PassageExtractable(), AttachmentInfo, onDemandPlan

### Community 119 - "self_contained"
Cohesion: 0.13
Nodes (8): Client, run(), self_contained(), make_chat_fixture(), make_docx(), make_text_pdf(), make_xlsx(), _zip()

### Community 120 - "NewServer"
Cohesion: 0.18
Nodes (8): Main(), startSession(), TestReadLineLimits(), NewServer(), readLine(), Backend, Config, limitWriter

### Community 121 - "PullRegistry"
Cohesion: 0.21
Nodes (7): pull, PullProgress, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "session"
Cohesion: 0.33
Nodes (3): resp, session, toolResult

### Community 123 - "rename_mask.go"
Cohesion: 0.14
Nodes (25): jsNum, maskEntry, MaskOptions, maskResult, MaskRow, compileFind(), computeMask(), formatJSNumber() (+17 more)

### Community 124 - "requireXattrs"
Cohesion: 0.38
Nodes (11): TestQA2QuarantineBsdtarAndOpen(), quarantineOf(), requireXattrs(), TestCopyMovePreserveXattrs(), TestExtractPropagatesQuarantine(), ApplyQuarantine(), GetXattr(), Quarantine() (+3 more)

### Community 125 - "rulesEngine"
Cohesion: 0.17
Nodes (9): ruleBaseline, RuleLogEntry, ruleRunOut, rulesEngine, ruleSig, ruleWalkItem, runMode, ruleSigOf() (+1 more)

### Community 127 - "19.16 Frontend as built (v1.0, web UI)"
Cohesion: 0.22
Nodes (9): 19.16 Frontend as built (v1.0, web UI), api(), ApiError, checkRestart(), quitApp(), saveTabs(), serializeTabs(), serverRestarted() (+1 more)

### Community 128 - "MovePath"
Cohesion: 0.22
Nodes (14): forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFFinderTrashFailureFallsBackToHomeTrash(), TestFFinderTrashIsRestorable() (+6 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "mcpProc"
Cohesion: 0.18
Nodes (10): e2eEnv(), startMCP(), stromBinary(), TestE2EAgainstRunningServer(), TestE2EStartsHeadlessServer(), newSessionWith(), testHome(), TestToolsNothingShared() (+2 more)

### Community 131 - "cmpItem"
Cohesion: 0.19
Nodes (12): bxCmp, cmpItem, cmpState, SyncItem, syncPlanResp, SyncSummary, buildSyncPlan(), syncDecide() (+4 more)

### Community 132 - "fseventsWatcher"
Cohesion: 0.31
Nodes (4): editWatcher, fseventsBatch, fseventsWatcher, newEditWatcher()

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 134 - "parseTIFFExif"
Cohesion: 0.29
Nodes (8): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated(), TestExifReader()

### Community 135 - "previewEntry"
Cohesion: 0.17
Nodes (19): appendMarked(), applyPreviewVisibility(), folderIcon(), markPassageIn(), passageTermsRe(), previewCurrent(), previewEntry(), previewKind() (+11 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 140 - "rawFavorite"
Cohesion: 0.33
Nodes (8): rawFavorite, fileURLPath(), field(), parseRawFavorites(), rawFromItem(), truthy(), favKey(), sameFavorites()

### Community 141 - "dirPoller"
Cohesion: 0.36
Nodes (5): dirPoller, pollSig, dirSignature(), newDirPoller(), TestDirPollerSkipsBigDirs()

### Community 142 - "archIndex"
Cohesion: 0.06
Nodes (34): archCache, archIndex, archNode, archRef, ctlReader, mtreeEntry, archVPath(), bsdtarError() (+26 more)

### Community 143 - ".set"
Cohesion: 0.25
Nodes (3): pollBackend, equalStrings(), startFSEvents()

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "mcp_api_test.go"
Cohesion: 0.12
Nodes (17): claudeResp, mcpFixture, detectIndent(), claudeFixture(), TestClaudeDesktopCreate(), TestClaudeDesktopInvalid(), TestClaudeDesktopMergePreserves(), TestLineDiff() (+9 more)

### Community 146 - "ParsePlist"
Cohesion: 0.16
Nodes (16): KeyedArchiver, UID, IsBplist(), ParseBplist(), sortedKeys(), toAny(), TestBplistCorruptNoPanic(), TestBplistPythonVector() (+8 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "Settings"
Cohesion: 0.05
Nodes (33): defaultsError, defaultsStore, fileStore, settingKind, Settings, settingSpec, SettingsStore, thumbEntry (+25 more)

### Community 149 - "syncPlans"
Cohesion: 0.13
Nodes (11): syncPair, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep, stampNow(), stampOfEntry() (+3 more)

### Community 150 - "init"
Cohesion: 0.40
Nodes (4): init(), ForDir(), TestInitHook(), RegisterInitHook()

### Community 151 - "iapi"
Cohesion: 0.29
Nodes (13): free_port(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart(), t_ollama_button() (+5 more)

### Community 152 - "LogWriter"
Cohesion: 0.16
Nodes (8): RedactWriter, TestLogWriterRotation(), TestRedact(), LogWriter, OpenLog(), Redact(), actReadCapped(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.18
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "time.Duration"
Cohesion: 0.11
Nodes (21): Anthropic, HardwareProbe, httpBase, OpenAI, Options, PowerProbe, bxDup, dupGroup (+13 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "m_undo.go"
Cohesion: 0.28
Nodes (6): nodeState(), undoableLocked(), undoKind(), userTouchedSince(), EdgeChange, NodeState

### Community 158 - "PowerState"
Cohesion: 0.36
Nodes (5): PowerState, staticPower, SystemPower, ParsePower(), runOut()

### Community 159 - "mcp/schema.go"
Cohesion: 0.25
Nodes (10): TestSchemaValidate(), arr(), boolp(), enum(), intp(), nonEmpty(), obj(), openObj() (+2 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.25
Nodes (8): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 162 - "Contributing to Strom"
Cohesion: 0.29
Nodes (7): Before you open a pull request, Contributing to Strom, Getting started, License, Principles, Reporting bugs, Test data and examples

### Community 163 - "openRename"
Cohesion: 0.39
Nodes (9): openRename(), loadMeta(), paint(), render(), rowEl(), schedule(), showRenameErrors(), tokenBtn() (+1 more)

### Community 164 - "Experimental features"
Cohesion: 0.29
Nodes (7): Agents (MCP), Ask, context packs and the gardener, Build an experimental Strom, Chat with your files, Experimental features, Language models, Privacy levels with models

### Community 165 - "ParseBookmark"
Cohesion: 0.19
Nodes (12): bmWriter, BookmarkSpec, BuildBookmark(), ParseBookmark(), TestBookmarkCorrupt(), TestBookmarkRelativeURL(), TestBookmarkRoundtrip(), FuzzBookmark() (+4 more)

### Community 166 - "10. Automation"
Cohesion: 0.33
Nodes (6): 10. Automation, Actions, Apple Shortcuts, Folder rules, Links, Local API for scripts

### Community 167 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 168 - "usageResult"
Cohesion: 0.39
Nodes (5): UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 173 - ".Ask"
Cohesion: 0.33
Nodes (4): AskQuery, AskVocabulary, AskSchema(), jsonList()

### Community 174 - "Pin"
Cohesion: 0.38
Nodes (3): Pin, pinsDoc, pinsResp

### Community 175 - "maskCtx"
Cohesion: 0.25
Nodes (11): maskCtx, formatDuration(), applyMask(), maskMetaToken(), maskMetaValue(), maskToken(), pad2(), substrSpec() (+3 more)

### Community 177 - "8. Strom Mind"
Cohesion: 0.33
Nodes (6): 8. Strom Mind, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 179 - "Rule"
Cohesion: 0.11
Nodes (17): compiledRule, Rule, ruleCond, RuleCondition, RuleMatch, RulePlanEntry, rulesDoc, ruleTestResp (+9 more)

### Community 180 - "metaData"
Cohesion: 0.19
Nodes (8): metaData, ruleItem, TestFCloudOnlyNeverRead(), readLocalMeta(), expandRuleTokensMeta(), ruleNeedsTaken(), ruleNumMatch(), ruleStrMatch()

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "watchBackend"
Cohesion: 0.43
Nodes (7): watchBackend, newWatchBackend(), newEditWatcher(), newWatchBackend(), newWatchBackend(), newPollBackend(), watchTunables()

### Community 183 - "t_mind_undo"
Cohesion: 0.48
Nodes (5): t_mind_undo(), accept(), click(), wait(), why()

### Community 185 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 187 - "15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight"
Cohesion: 0.33
Nodes (6): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "4. API contract (JSON)"
Cohesion: 0.40
Nodes (5): 4. API contract (JSON), Endpoints, Entry object, Platform layer, Process flags

### Community 192 - "LoadPolicy"
Cohesion: 0.22
Nodes (3): alwaysPolicy, LoadPolicy, LoadPolicyFunc

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - "11. v0.5 — "Feels like part of macOS": system language + Finder setup"
Cohesion: 0.50
Nodes (4): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, Bookmark

### Community 195 - "5. UI design"
Cohesion: 0.50
Nodes (4): 5. UI design, Behaviour, Element IDs (contract for smoke tests — must exist), Keyboard map (Ctrl and ⌘ both accepted)

### Community 196 - "8. v0.2 — Evolution (contract addendum)"
Cohesion: 0.67
Nodes (3): 8. v0.2 — Evolution (contract addendum), New / changed endpoints, UI additions — element contract

### Community 197 - "xmlValue"
Cohesion: 0.48
Nodes (5): xmlText(), xmlValue(), plistNext(), plistText(), plistValue()

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 215 - "go_pkg_time"
Cohesion: 0.13
Nodes (11): exitErr, HTTPError, pickTree, treeFile, treePlace, GardenSchema(), detachedAttr(), signalGroup() (+3 more)

## Knowledge Gaps
- **35 isolated node(s):** `bxFix`, `bxFix`, `fixture`, `.appVersion`, `.logPath` (+30 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 875 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **66 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `Strom — Explorer-style file manager for macOS`, `mcp_filter.go`, `Visible`, `StromNotifier`, `Service`, `19.16 Frontend as built (v1.0, web UI)`?**
  _High betweenness centrality (0.180) - this node is a cross-community bridge._
- **Are the 139 inferred relationships involving `main()` (e.g. with `_reset()` and `t_a11y_dialogs()`) actually correct?**
  _`main()` has 139 INFERRED edges - model-reasoned connections that need verification._
- **What connects `bxFix`, `bxFix`, `fixture` to the rest of the system?**
  _35 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06110283159463487 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `19.16 Frontend as built (v1.0, web UI)` to `FakeOllama`, `syncTree`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `run`, `updateChrome`?**
  _High betweenness centrality (0.117) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.030421377183967112 - nodes in this community are weakly interconnected._
- **Why does `FakeOllama` connect `FakeOllama` to `iapi`, `main`, `smoke.py`, `19.16 Frontend as built (v1.0, web UI)`?**
  _High betweenness centrality (0.101) - this node is a cross-community bridge._