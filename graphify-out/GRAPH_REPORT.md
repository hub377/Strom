# Graph Report - Strom  (2026-12-01)

## Corpus Check
- 333 files · ~603,182 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 14 file(s) not represented in the graph (top: .css 7, (none) 4, .pbxproj 1)

## Summary
- 6228 nodes · 21854 edges · 273 communities (193 shown, 80 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 4295 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `066196c0`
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
- Mind
- chat.js
- Proposal
- job
- Usage
- badRequest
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
- errMessage
- context.Context
- run
- go_pkg_errors
- Service
- tree.js
- rulesEngine
- newRulesFix
- NativeChrome
- Server
- extractWith
- StromWebView
- ExtractPDFBytes
- time.Time
- mcp_filter.go
- Fold
- invalidate
- session
- TrashResult
- Segment
- api
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbs_test.go
- NativeExtractBridge
- a11y
- dirPoller
- Service
- sortedKeys
- .nowMs
- attach
- .actionsRun
- closeMenus
- ChatStep
- onPane
- tools.js
- OllamaInstall
- 21. v1.1.3 — Safety release (review of 1.1.2)
- RegisterExtension
- Updates
- connectEvents
- Gardener
- time.Duration
- net/url.Values
- bindPane
- h
- workspaces.go
- displayName
- treedata.js
- Tag
- look.test.js
- ollamaManager
- native.js
- MarshalBplist
- watch_test.go
- chatFixAt
- 19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native
- main
- privacy_test.go
- MovePathCtl
- pilot.test.js
- pilot.js
- draw
- ollama_launch_test.go
- ContinuityImporter
- .retrieve
- openUsage
- openRules
- FileKeys
- Read
- Strom 1.1.3
- main
- hold
- Strom — Explorer-style file manager for macOS
- favorites.go
- openCompare
- ai/settings.go
- privacy.go
- Changelog
- Runner
- os.FileInfo
- CopyControl
- fmtSize
- icon
- treecam.js
- archNode
- Cocoa
- archive.go
- metaData
- NewService
- fakeProc
- mindFixtureFiles
- PullRegistry
- errUnsupportedArchive
- rename_mask.go
- nativeBridge
- Guard
- .ChatJSON
- Privacy
- fill
- Settings
- mcpProc
- cmpItem
- Path
- FakeOllama
- openRowMenu
- previewEntry
- createPage
- build
- fakeFS
- Pilot
- StromNotifier
- NewTest
- versionStem
- setDropTarget
- animTo
- newChatFix
- testing.F
- kaDecoder
- fileStore
- f_syncguard.go
- workQueue
- iapi
- LogWriter
- Strom — reimplementation plan after the 1.1.2 review
- nonTestAPI
- Strom privacy statement
- El
- setView
- PowerState
- Prefs
- parseTIFFExif
- watchHub
- Client
- openRename
- fatmerge/main.go
- ParseBookmark
- SettingsStore
- mcpGuards
- .eval
- theme.js
- live.js
- treeview.js
- fakeServer
- cancelRename
- .add
- defaultsStore
- maskCtx
- New
- decodeCharset
- fakeOps
- .__init__
- run
- Dirs
- 10. v0.4 — "Polish & robustness"
- BuildFavoritesSFL
- UID
- usageResult
- 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- .decode
- plistFragment
- fix
- LoadPolicy
- openConnect
- bxFix
- jsNum
- sseWriter
- os.File
- Claude and other agents (MCP)
- 4. API contract (JSON)
- Use Strom from Claude and other agents (MCP)
- StromDev
- fixture
- volumes_darwin.go
- makeBigDir
- pathGate
- redirectTransport
- 11. v0.5 — "Feels like part of macOS": system language + Finder setup
- .undo
- Run
- usage-check.sh
- diag.js
- ChainError
- friendlyErr
- WriteError
- pickTree
- readError
- UnreadableError
- abortError
- TargetExistsError
- t_quarantine
- brResult
- .mkdirB
- fullDiskAccess
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- strom

## God Nodes (most connected - your core abstractions)
1. `API` - 301 edges
2. `main()` - 182 edges
3. `writeJSON()` - 125 edges
4. `newFixture()` - 119 edges
5. `fail()` - 103 edges
6. `AppDelegate` - 88 edges
7. `badRequest()` - 78 edges
8. `newFix()` - 77 edges
9. `h()` - 76 edges
10. `wait_fn()` - 67 edges

## Surprising Connections (you probably didn't know these)
- `1. Architecture decisions (AD)` --references--> `Privacy`  [INFERRED]
  docs/PLAN.md → internal/ai/privacy.go
- `17.6 Folder sync (extends Compare Folders)` --references--> `conflict()`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/api.go
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `20.2 Passages and index` --references--> `loc()`  [INFERRED]
  docs/DESIGN.md → web/static/tree/strom-gestures.js
- `Index` --references--> `loc()`  [INFERRED]
  docs/DESIGN.md → web/static/tree/strom-gestures.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (273 total, 80 thin omitted)

### Community 0 - "main.go"
Cohesion: 0.08
Nodes (16): exitErr, HTTPError, RejectedError, claudeResp, cmpReq, diagReq, pathResp, setResp (+8 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (78): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+70 more)

### Community 2 - "API"
Cohesion: 0.03
Nodes (42): 17.10 Tests, 17.11 Backend as built (v0.8), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches), 17.6 Folder sync (extends Compare Folders), 17.7 Disk usage map (+34 more)

### Community 3 - "net/http.Request"
Cohesion: 0.09
Nodes (22): allow(), init(), decode(), decodeLimit(), fail(), method(), writeErr(), writeJSON() (+14 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (115): bxActions, bxRun, bxSSE, mcpFixture, TestStopExternalNeverKillsByNameB11(), parseExtList(), readActionHeader(), TestActionsSelectFromStdout() (+107 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (109): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20.9 Frontend as built (1.1, web UI) (+101 more)

### Community 6 - "newFixture"
Cohesion: 0.04
Nodes (105): arcEnt, errResp, TestAIAppleBridgeRoutes(), TestAIOllamaStartStopRoutes(), TestAISettingsRoute(), setBsdtarPath(), TestBsdtarBackedArchive(), tarSeed() (+97 more)

### Community 7 - "platform.go"
Cohesion: 0.15
Nodes (30): createReq, httpError, License, opResp, opResult, pickRoots, place, section (+22 more)

### Community 8 - "go_pkg_strings"
Cohesion: 0.16
Nodes (17): jsonMember, linkReq, detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), objectMembers() (+9 more)

### Community 9 - "newFix"
Cohesion: 0.04
Nodes (88): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), TestChatExtractiveAndFallbacks(), originHost() (+80 more)

### Community 10 - "AppDelegate"
Cohesion: 0.04
Nodes (5): 16.7 As built (v0.7.0), AppDelegate, .appVersion, .logPath, Info

### Community 11 - "Mind"
Cohesion: 0.03
Nodes (36): mindState, rootsResp, init(), ForDir(), commonDir(), containsStr(), countUnder(), walkSkipped() (+28 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.04
Nodes (41): 21.5 Proposal safety (internal/mind proposals, m_*.go), mindFix, plural(), jaccard(), newAgg(), PrivacyLabel(), mergeableNames(), mergeKey() (+33 more)

### Community 14 - "job"
Cohesion: 0.07
Nodes (33): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), job, JobConflict, JobCounts, jobDecision, jobManager, JobResult, jobStart (+25 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (25): Anthropic, Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest (+17 more)

### Community 16 - "badRequest"
Cohesion: 0.07
Nodes (36): 19.18 Learned working folders (1.1.2, internal/mind/learn.go), jobReq, maskEntry, mindOps, replaceResult, RuleAction, ruleExec, RuleResult (+28 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.05
Nodes (60): ancestors(), api(), ApiError, applyThumb(), cancelAddress(), cfCard(), checkRestart(), closeInfo() (+52 more)

### Community 19 - "Entry"
Cohesion: 0.06
Nodes (40): 9.2 Archive virtual paths, branchEntry, ChangeHook, Entry, entrySorter, FinderSavedSearch, infoResp, listResp (+32 more)

### Community 20 - "smoke.py"
Cohesion: 0.07
Nodes (18): serve(), main(), notes_html(), main(), report(), self_contained(), check(), host_has_ollama() (+10 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (51): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+43 more)

### Community 22 - "passageStore"
Cohesion: 0.05
Nodes (34): bm25Tokens(), NewBM25(), sortHits(), TestBM25(), newGraph(), newWorkQueue(), New(), TestDecayAndPrune() (+26 more)

### Community 23 - ".Chat"
Cohesion: 0.05
Nodes (45): 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), 21.7 Window (web/static), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat`, `POST /api/mind/passages` (+37 more)

### Community 24 - "Visible"
Cohesion: 0.05
Nodes (28): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), cloneEvidence(), ctxRank(), round3(), typeRank(), validEntityType(), PackRequest, humanSize() (+20 more)

### Community 25 - "tools.go"
Cohesion: 0.08
Nodes (47): isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), TestSchemaValidate(), resourceErr(), resourceURI(), arr() (+39 more)

### Community 26 - "Node"
Cohesion: 0.07
Nodes (18): containsFold(), cloneNode(), nameOf(), aliasKey(), edgeKey(), srcRank(), symmetric(), simThreshold() (+10 more)

### Community 27 - "errMessage"
Cohesion: 0.08
Nodes (31): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), brItem, movePair, OpObserver, replacedItem, ruleUndoStep, treeSig, conflict() (+23 more)

### Community 28 - "context.Context"
Cohesion: 0.06
Nodes (17): ModelInfo, recModels, ExecRunner(), pathsOf(), ExecRunner(), hash32(), LexicalVector(), tokenWeight() (+9 more)

### Community 29 - "run"
Cohesion: 0.11
Nodes (54): 19.16 Frontend as built (v1.0, web UI), afterMutation(), closeResultView(), cloudAction(), commandList(), commitRename(), compressSelection(), computeFolderSizes() (+46 more)

### Community 30 - "go_pkg_errors"
Cohesion: 0.12
Nodes (18): ArchivedObject, Dict, MutableData, Set, UUIDBytes, savedSearch, getxattr(), mapXattrErr() (+10 more)

### Community 31 - "Service"
Cohesion: 0.06
Nodes (22): Hardware, HardwareProbe, ProviderHealth, RecommendedModel, StaticProbe, step, SystemProbe, TierInfo (+14 more)

### Community 32 - "tree.js"
Cohesion: 0.09
Nodes (43): anchor(), applyShape(), branchAt(), branchPoint(), carryClaim(), content(), depth(), fk() (+35 more)

### Community 33 - "rulesEngine"
Cohesion: 0.08
Nodes (26): compiledRule, Rule, ruleBaseline, ruleCond, RuleCondition, RuleLogEntry, RuleMatch, RulePlanEntry (+18 more)

### Community 34 - "newRulesFix"
Cohesion: 0.07
Nodes (42): rulesFix, TestNativePDFBridge(), TestLearnedFoldersAPI(), mindFix, has(), newMindFix(), TestMindAPIAgentsLimited(), TestMindAPIBasics() (+34 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (12): FlippedView, .isFlipped, Glass, liquid, off, vibrancy, Look, classic (+4 more)

### Community 36 - "Server"
Cohesion: 0.08
Nodes (26): Schema, TestSchemaValidate(), extractJSONText(), MarshalSchema(), ParseSchema(), ValidateJSON(), SetAppLogger(), Main() (+18 more)

### Community 37 - "extractWith"
Cohesion: 0.08
Nodes (29): extractKind(), extractWith(), extractOffice(), readLimited(), runGoExtractor(), stripXML(), cleanText(), DefaultMetadata() (+21 more)

### Community 38 - "StromWebView"
Cohesion: 0.11
Nodes (3): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.08
Nodes (30): applyDifferences(), ascii85Decode(), asciiHex(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune() (+22 more)

### Community 40 - "time.Time"
Cohesion: 0.07
Nodes (21): healthCache, LoadPolicy, testClock, fakeRun, actShortcutsCache, evHub, openTemps, stallMap (+13 more)

### Community 41 - "mcp_filter.go"
Cohesion: 0.11
Nodes (23): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpRoute, mcpScope, TestChatMCPScope(), init(), withMCPHeader(), LevelFromMap() (+15 more)

### Community 42 - "Fold"
Cohesion: 0.07
Nodes (33): HighlightTerms(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1() (+25 more)

### Community 43 - "invalidate"
Cohesion: 0.12
Nodes (41): applyQuery(), branchBy(), fileById(), fileOnto(), fire(), focusTopic(), forget(), invalidate() (+33 more)

### Community 44 - "session"
Cohesion: 0.08
Nodes (20): canaryFix, p1Agent, p1Backend, p1Exchange, p1Session, jsonStrings(), mustJSON(), newCanaryFix() (+12 more)

### Community 45 - "TrashResult"
Cohesion: 0.08
Nodes (14): fakePlatform, finderLikePlatform, nonRestorable, pathPresent(), finderTrash(), Platform, Test, start() (+6 more)

### Community 46 - "Segment"
Cohesion: 0.11
Nodes (31): ctlReader, readCloser, readTagger, toolsCtxReader, collapseSpace(), emlBody(), extractEML(), Segment (+23 more)

### Community 47 - "api"
Cohesion: 0.13
Nodes (39): api(), entryIcon(), fallbackToast(), field(), fmtDate(), has(), hook(), loadActions() (+31 more)

### Community 48 - "mustSettings"
Cohesion: 0.12
Nodes (31): MindModels, TestChatStreamOllamaNotRunning(), mustSettings(), newFake(), newTestService(), ollamaFake(), writeJ(), procMemTotal() (+23 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.11
Nodes (12): Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription, timeout (+4 more)

### Community 51 - "v08_test.go"
Cohesion: 0.09
Nodes (31): tiffBO, tiffBuilder, tiffTag, undoListResp, undoToResp, buildTIFF(), exifJPEG(), findNode() (+23 more)

### Community 52 - "thumbs_test.go"
Cohesion: 0.13
Nodes (24): downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), thumbFromReader(), tiffOrientation() (+16 more)

### Community 53 - "NativeExtractBridge"
Cohesion: 0.13
Nodes (8): StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome, PageText

### Community 54 - "a11y"
Cohesion: 0.12
Nodes (33): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+25 more)

### Community 55 - "dirPoller"
Cohesion: 0.11
Nodes (15): dirPoller, inotifyBackend, kqueueBackend, pollBackend, pollSig, watchBackend, newWatchBackend(), newWatchBackend() (+7 more)

### Community 56 - "Service"
Cohesion: 0.07
Nodes (15): FavCandidate, FavDiag, Options, Runner, Snapshot, candidateNames(), classifyErr(), diagStatus() (+7 more)

### Community 57 - "sortedKeys"
Cohesion: 0.08
Nodes (20): bxFix, writeFileAtomicMode(), cloneProposal(), sortedKeys(), TestVectorsFileFormat(), namePatternOf(), readVectors(), writeStreamAtomic() (+12 more)

### Community 59 - "attach"
Cohesion: 0.14
Nodes (26): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+18 more)

### Community 60 - ".actionsRun"
Cohesion: 0.13
Nodes (18): Action, actRun, actArgBytes(), actEnv(), actExec(), actInterpreter(), actLookPath(), actPath() (+10 more)

### Community 61 - "closeMenus"
Cohesion: 0.11
Nodes (30): applyIconSize(), applySettings(), closeMenu(), closeMenus(), closeSub(), fillMenu(), finderPref(), menuKeydown() (+22 more)

### Community 62 - "ChatStep"
Cohesion: 0.12
Nodes (17): Streamer, 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), Implementation notes, deviations and tests, collectOllama(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+9 more)

### Community 63 - "onPane"
Cohesion: 0.16
Nodes (29): activatePane(), applyDualLayout(), assignPaneIds(), closeTab(), collapseBreadcrumb(), loadSmart(), loadTab(), makeTab() (+21 more)

### Community 64 - "tools.js"
Cohesion: 0.13
Nodes (27): applyMask(), btn(), commandGroup(), computeRename(), confirmDlg(), confirmFor(), escapeRe(), fmtDuration() (+19 more)

### Community 65 - "OllamaInstall"
Cohesion: 0.14
Nodes (12): fakeLauncher, noLauncher, OllamaInstall, OllamaProcess, SystemLauncher, isDefaultOllamaHost(), ollamaHost(), serveDetached() (+4 more)

### Community 66 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.09
Nodes (16): 21.1 Tooling (scripts), 21.2 Privacy evaluator and provider locality (internal/ai), 21.3 Content gates (internal/platform, internal/mind), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), 0. Status, max64(), dateOf() (+8 more)

### Community 67 - "RegisterExtension"
Cohesion: 0.08
Nodes (24): CloseHook, Extension, RegisterCloseHook(), RegisterExtension(), init(), isDataless(), init(), cloudOnlyPath() (+16 more)

### Community 68 - "Updates"
Cohesion: 0.09
Nodes (7): experimental(), MainMenu, MenuCommand, FileDragSource, Updates, Security, Sparkle

### Community 69 - "connectEvents"
Cohesion: 0.12
Nodes (28): cancelConflictJob(), closeConflict(), conflictKeydown(), connectEvents(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs() (+20 more)

### Community 70 - "Gardener"
Cohesion: 0.15
Nodes (10): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, GardenSummary, gardenProblem() (+2 more)

### Community 71 - "time.Duration"
Cohesion: 0.13
Nodes (18): httpBase, Options, bxDup, dupGroup, NewAnthropic(), TestChatStreamProviders(), NewOllama(), NewOpenAI() (+10 more)

### Community 72 - "net/url.Values"
Cohesion: 0.12
Nodes (10): searchResp, textResp, fixture, fixture, idempotencyKey(), isConnErr(), fakeCall, fakeMind (+2 more)

### Community 73 - "bindPane"
Cohesion: 0.14
Nodes (27): addRecent(), announce(), applyColumnWidths(), applyNav(), bindFilter(), bindPane(), emitSelection(), entryOf() (+19 more)

### Community 74 - "h"
Cohesion: 0.26
Nodes (27): copyText(), h(), openAbout(), fill(), openSettings(), checkbox(), copyable(), diagLines() (+19 more)

### Community 75 - "workspaces.go"
Cohesion: 0.13
Nodes (19): ckResult, dupFile, Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown() (+11 more)

### Community 76 - "displayName"
Cohesion: 0.14
Nodes (26): addPins(), buildNav(), currentPins(), displayName(), finderFavorites(), folderIcon(), loadChildren(), loadFinder() (+18 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "Tag"
Cohesion: 0.16
Nodes (23): tagsReq, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir(), ChangeTags() (+15 more)

### Community 79 - "look.test.js"
Cohesion: 0.09
Nodes (14): assert, fs, path, STATIC, test, assert, fs, INFO (+6 more)

### Community 80 - "ollamaManager"
Cohesion: 0.17
Nodes (7): OllamaLauncher, ollamaManager, OllamaStatus, 1.0.1: Ollama auto-start, Stop Ollama, "Use AI models", newOllamaManager(), NoOllamaLauncher(), isLoopbackURL()

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): 17.13 Native as built (v0.8, Swift shell), call(), editable(), importFromiPhone(), key(), openWorkspace(), qlMove(), run() (+4 more)

### Community 82 - "MarshalBplist"
Cohesion: 0.13
Nodes (22): URLString, capBuffer, encCount(), encInt(), encString(), encUint(), IsBplist(), MarshalBplist() (+14 more)

### Community 83 - "watch_test.go"
Cohesion: 0.17
Nodes (17): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchCap() (+9 more)

### Community 84 - "chatFixAt"
Cohesion: 0.12
Nodes (23): chatFixAt(), TestChatModelCloudGatingAndHistory(), TestPassageIndexRetrieveAndPrivacy(), TestPassagesNativeTruncated(), TestRetrieveVectorsAndDeterminism(), docxFixture(), extractT(), mustContain() (+15 more)

### Community 85 - "19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native"
Cohesion: 0.10
Nodes (19): LogEntry, LogFilter, TransLog, 19.10 HTTP API (internal, token-protected like the rest), 19.11 iPhone (Continuity), 19.12 Release quality bar (1.0), 19.14 AI layer as built (internal/ai, internal/fsapi/ai_api.go), 19.1 Data model (internal/mind) (+11 more)

### Community 86 - "main"
Cohesion: 0.10
Nodes (21): FinderNewWindowFunc, ExpandPath(), TestMain(), DefaultConfigDir(), RegisterFinderNewWindow(), SettingsDefaults(), StartFolder(), TestStartFolder() (+13 more)

### Community 87 - "privacy_test.go"
Cohesion: 0.23
Nodes (21): NewPrivacy(), osFS(), BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104() (+13 more)

### Community 88 - "MovePathCtl"
Cohesion: 0.14
Nodes (23): TestCrossDeviceMoveChecks(), TestRestoreFromTrashRemovesTrashinfo(), forceCrossDevice(), fread(), fwrite(), TestFCleanupFailedCopyKeepsExisting(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget() (+15 more)

### Community 89 - "pilot.test.js"
Cohesion: 0.10
Nodes (9): assert, test, assert, test, assert, test, assert, test (+1 more)

### Community 90 - "pilot.js"
Cohesion: 0.21
Nodes (22): act(), ask(), clamp(), click(), d(), draw(), fire(), hands() (+14 more)

### Community 91 - "draw"
Cohesion: 0.21
Nodes (23): capsule(), centre(), clamp(), docIcon(), dot(), draw(), drawMorph(), drawMorphRow() (+15 more)

### Community 92 - "ollama_launch_test.go"
Cohesion: 0.30
Nodes (19): freeAddr(), launchService(), serveOllamaAt(), TestOllamaConcurrentCallersOneStart(), TestOllamaLazyStartOnConnectionRefused(), TestOllamaMindTrigger(), TestOllamaNoStartWhenNotAllowed(), TestOllamaRateLimitAndGiveUp() (+11 more)

### Community 94 - ".retrieve"
Cohesion: 0.10
Nodes (20): TestChunkSegments(), normalizeSegments(), normalizeText(), truncateUTF8(), breakPoint(), ChunkSegments(), chunkText(), isSpaceByte() (+12 more)

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.26
Nodes (22): openRules(), actRow(), changed(), condRow(), confirmDiscard(), load(), newFrom(), opsFor() (+14 more)

### Community 97 - "FileKeys"
Cohesion: 0.15
Nodes (7): FileKeys, Keychain, KeyStore, Runner, NewKeychain(), TestKeychainCommands(), writeFileAtomic()

### Community 98 - "Read"
Cohesion: 0.19
Nodes (18): Client, Instance, Forward(), NewClient(), Path(), pidAlive(), Read(), Remove() (+10 more)

### Community 99 - "Strom 1.1.3"
Cohesion: 0.10
Nodes (21): About, Actions, Apple Shortcuts, Automation, Build, Chat with your files, Command line (`strom`), Folder rules (+13 more)

### Community 100 - "main"
Cohesion: 0.17
Nodes (17): check(), main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned() (+9 more)

### Community 101 - "hold"
Cohesion: 0.13
Nodes (21): ago(), bigIcon(), fillCard(), fillWhy(), fmtWhen(), hold(), markPicks(), mk() (+13 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.10
Nodes (20): 12.1 Settings — Apple HIG, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 14. v0.5 — Native macOS app (Swift shell), 18. (dropped) Expected Files, 1. Goals, 2. Architecture (+12 more)

### Community 103 - "favorites.go"
Cohesion: 0.22
Nodes (15): rawFavorite, finderResp, fileURLPath(), classify(), classifyAll(), field(), folderHint(), Favorite (+7 more)

### Community 104 - "openCompare"
Cohesion: 0.21
Nodes (20): lsGet(), lsSet(), openCompare(), applyFilter(), eligible(), hasJobs(), picked(), picks() (+12 more)

### Community 105 - "ai/settings.go"
Cohesion: 0.20
Nodes (14): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Settings (+6 more)

### Community 106 - "privacy.go"
Cohesion: 0.23
Nodes (11): folderID, FolderLevel, match, parentEntry, PrivacyInfo, privSnap, levelRank(), moreRestrictive() (+3 more)

### Community 107 - "Changelog"
Cohesion: 0.11
Nodes (19): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+11 more)

### Community 109 - "os.FileInfo"
Cohesion: 0.11
Nodes (17): brPlan, actPermProblem(), actScriptBlocked(), statFlags(), statFlags(), ruleDateAdded(), ruleDateAdded(), ruleDateAdded() (+9 more)

### Community 110 - "CopyControl"
Cohesion: 0.16
Nodes (14): ctlItem(), writeZip(), writeZipCtl(), copyFile(), CopyTree(), copyTree(), CopyTreeCtl(), CopyTreeReport() (+6 more)

### Community 111 - "fmtSize"
Cohesion: 0.15
Nodes (19): ariaLabel(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), normTag(), paintTags(), rowHtml() (+11 more)

### Community 112 - "icon"
Cohesion: 0.20
Nodes (19): actionIcon(), closeModal(), highlight(), icon(), openDuplicates(), chosen(), loadMeta(), worker() (+11 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "archNode"
Cohesion: 0.20
Nodes (6): archNode, archVPath(), extractPerm(), skipOnExtract(), skippable(), archParent()

### Community 115 - "Cocoa"
Cohesion: 0.17
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, TitleBarDoubleClick, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 116 - "archive.go"
Cohesion: 0.20
Nodes (9): archCache, archIndex, archRef, archiveFormatOf(), isArchiveEntry(), newArchIndex(), nonRegular(), parseArchive() (+1 more)

### Community 117 - "metaData"
Cohesion: 0.13
Nodes (15): metaData, MetaItem, metaResp, pathContentReadable(), mdlsBatch(), parseMdlsPlist(), plistNum(), plistStr() (+7 more)

### Community 118 - "NewService"
Cohesion: 0.14
Nodes (17): darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission(), TestFWriterOffUntilReadWorked(), NewService() (+9 more)

### Community 119 - "fakeProc"
Cohesion: 0.15
Nodes (3): fakeProc, sysProcess, sysLocaleCache

### Community 120 - "mindFixtureFiles"
Cohesion: 0.19
Nodes (13): mindGarden, MindAsk(), newPathGate(), mindFixtureFiles(), uniquePaths(), capturingOllama(), rawMessages(), TestAskVocabularyLevelFollowsSources() (+5 more)

### Community 121 - "PullRegistry"
Cohesion: 0.25
Nodes (6): pull, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "errUnsupportedArchive"
Cohesion: 0.19
Nodes (13): bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), findBsdtar(), globEscape(), mtreeUnvis() (+5 more)

### Community 123 - "rename_mask.go"
Cohesion: 0.24
Nodes (15): MaskOptions, maskResult, MaskRow, compileFind(), computeMask(), formatJSNumber(), init(), jsExpand() (+7 more)

### Community 124 - "nativeBridge"
Cohesion: 0.16
Nodes (5): nativeBridge, NativeJob, NativeResult, fakeNative, NativePDF

### Community 125 - "Guard"
Cohesion: 0.12
Nodes (15): Guard(), TestGuardEventsTokenParam(), TestFSecurityHeaders(), TestGuard(), TestGuardRefusesForeignOrigins(), TestGuardRawTokenParam(), contentType(), injectMeta() (+7 more)

### Community 126 - ".ChatJSON"
Cohesion: 0.15
Nodes (10): AskQuery, AskVocabulary, Meta, AskSchema(), jsonList(), isConnRefused(), ChatRequestSpec, privacyGate() (+2 more)

### Community 127 - "Privacy"
Cohesion: 0.24
Nodes (3): fsOps, Privacy, newPrivacy()

### Community 128 - "fill"
Cohesion: 0.17
Nodes (16): 9.1 Feature set and rationale, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration), 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation (+8 more)

### Community 129 - "Settings"
Cohesion: 0.17
Nodes (9): settingKind, Settings, settingSpec, checkUnknownValue(), effectiveSettings(), normalizeSetting(), sameSettingValue(), settingsSortedKeys() (+1 more)

### Community 130 - "mcpProc"
Cohesion: 0.14
Nodes (6): bsdtarReader, capReader, qlState, syscallKillGroup(), headlessStarter(), mcpProc

### Community 131 - "cmpItem"
Cohesion: 0.19
Nodes (12): bxCmp, cmpItem, cmpState, SyncItem, syncPlanResp, SyncSummary, buildSyncPlan(), syncDecide() (+4 more)

### Community 132 - "Path"
Cohesion: 0.17
Nodes (7): base_config(), make_chat_fixture(), make_docx(), make_fixture(), make_text_pdf(), make_xlsx(), _zip()

### Community 134 - "openRowMenu"
Cohesion: 0.17
Nodes (16): actionsSub(), canPaste(), checkPasteboard(), copyPathSub(), externalPasteboardFiles(), openBackgroundMenu(), openRowMenu(), openWith() (+8 more)

### Community 135 - "previewEntry"
Cohesion: 0.21
Nodes (16): appendMarked(), applyPreviewVisibility(), markPassageIn(), passageTermsRe(), previewCurrent(), previewEntry(), previewKind(), previewMulti() (+8 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "fakeFS"
Cohesion: 0.15
Nodes (3): fakeFS, fakeInfo, fnode

### Community 140 - "StromNotifier"
Cohesion: 0.17
Nodes (4): 19.17 Native as built (v1.0, Swift shell), StromNotifier, .supported, UserNotifications

### Community 141 - "NewTest"
Cohesion: 0.16
Nodes (13): newFFixture(), noTemps(), TestFReplaceJournalsRestorableTrash(), TestFReplaceKeepsOldWhenCopyFails(), TestFReplaceKeepsOldWhenTrashFails(), TestFTrashThroughFinderIsUndoable(), bxNewPick(), TestFoldersWatchedByDefaultBeforeAreDropped() (+5 more)

### Community 142 - "versionStem"
Cohesion: 0.17
Nodes (8): extFamily(), sizeClose(), versionParts(), versionStem(), chooseKeep(), itoa64(), TestM_VersionStems(), dupMember

### Community 143 - "setDropTarget"
Cohesion: 0.25
Nodes (15): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+7 more)

### Community 144 - "animTo"
Cohesion: 0.22
Nodes (15): animTo(), copyState(), findContent(), fit(), frameLeaves(), frameRelated(), frameTopic(), front() (+7 more)

### Community 145 - "newChatFix"
Cohesion: 0.16
Nodes (12): sseFrame, streamingOllama, mindFix, newChatFix(), newStreamingOllama(), readSSE(), TestChatCloudNeverGetsLocalPassages(), TestChatHistoryAndIndexRoutes() (+4 more)

### Community 146 - "testing.F"
Cohesion: 0.20
Nodes (11): FuzzXMLPlist(), TestXMLPlist(), ParseXMLPlist(), xmlText(), xmlValue(), fuzzArchive(), FuzzTarIndex(), FuzzZipIndex() (+3 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "fileStore"
Cohesion: 0.19
Nodes (5): fileStore, SecureAppSupport(), TestSecureAppSupport(), WriteFileAtomic(), settingsLog()

### Community 149 - "f_syncguard.go"
Cohesion: 0.29
Nodes (9): syncPair, syncPlans, syncSnapshot, syncSpec, syncStamp, syncStep, stampNow(), stampOfEntry() (+1 more)

### Community 150 - "workQueue"
Cohesion: 0.15
Nodes (3): QueueStatus, Status, workQueue

### Community 151 - "iapi"
Cohesion: 0.32
Nodes (13): free_port(), calls_of(), iapi(), instance(), ostate(), t_models_off(), t_ollama_autostart(), t_ollama_button() (+5 more)

### Community 152 - "LogWriter"
Cohesion: 0.20
Nodes (7): RedactWriter, TestLogWriterRotation(), TestRedact(), LogWriter, OpenLog(), Redact(), openLogger()

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.17
Nodes (11): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.2.0 — Trust (security and architecture; small Swift changes), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy (+3 more)

### Community 154 - "nonTestAPI"
Cohesion: 0.26
Nodes (9): fakeCall, fakeRunner, nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable(), withVolumes() (+1 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.17
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 157 - "setView"
Cohesion: 0.24
Nodes (12): classicList(), endMorph(), frameLeaf(), listRects(), markDone(), morphToList(), morphToTree(), nextTip() (+4 more)

### Community 158 - "PowerState"
Cohesion: 0.29
Nodes (7): PowerProbe, PowerState, staticPower, SystemPower, ParsePower(), runOut(), TestLoadPolicy()

### Community 159 - "Prefs"
Cohesion: 0.27
Nodes (8): Prefs, applyPrefsOverlay(), boolPref(), DefaultPrefs(), NormalizePrefs(), TestNormalizePrefs(), targetPath(), jsonToPlist()

### Community 160 - "parseTIFFExif"
Cohesion: 0.31
Nodes (7): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated()

### Community 161 - "watchHub"
Cohesion: 0.25
Nodes (3): watchHub, watchInternal, watchPage

### Community 163 - "openRename"
Cohesion: 0.29
Nodes (11): check(), openRename(), loadMeta(), paint(), render(), rowEl(), schedule(), showRenameErrors() (+3 more)

### Community 164 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 165 - "ParseBookmark"
Cohesion: 0.31
Nodes (8): bmWriter, BookmarkSpec, BuildBookmark(), ParseBookmark(), TestBookmarkCorrupt(), TestBookmarkRelativeURL(), TestBookmarkRoundtrip(), FuzzBookmark()

### Community 166 - "SettingsStore"
Cohesion: 0.27
Nodes (7): SettingsStore, NewSettings(), defaultsWriteArgs(), NewSettingsStore(), fakeDefaults(), TestSettingsDefaultsMissingDomain(), TestSettingsDefaultsStore()

### Community 167 - "mcpGuards"
Cohesion: 0.29
Nodes (3): mcpGuards, mcpIdemEntry, mcpRecorder

### Community 168 - ".eval"
Cohesion: 0.36
Nodes (4): ruleItem, ruleNumMatch(), ruleStrMatch(), startOfDay()

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 172 - "fakeServer"
Cohesion: 0.28
Nodes (3): fakeServer, ollamaAt, recorded

### Community 173 - "cancelRename"
Cohesion: 0.28
Nodes (9): 17.12 Frontend as built (v0.8, web UI), afterUndo(), cancelRename(), editAddress(), listRequest(), refreshUndo(), searchParams(), undo() (+1 more)

### Community 174 - ".add"
Cohesion: 0.31
Nodes (4): mtreeEntry, decodeCP437(), errTooManyEntries(), normalizeMemberName()

### Community 175 - "defaultsStore"
Cohesion: 0.36
Nodes (3): defaultsError, defaultsStore, isDefaultsNotFound()

### Community 176 - "maskCtx"
Cohesion: 0.33
Nodes (9): maskCtx, formatDuration(), applyMask(), maskMetaToken(), maskMetaValue(), maskToken(), pad2(), substrSpec() (+1 more)

### Community 177 - "New"
Cohesion: 0.33
Nodes (7): NewFileKeys(), gardenService(), TestGardenerBackoffB05(), TestOllamaOnAnotherMachineB01(), New(), TestSettingsMergeValidate(), TestNoProviderButTheLexicalOneWithoutModels()

### Community 178 - "decodeCharset"
Cohesion: 0.28
Nodes (9): charsetReader(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16(), init() (+1 more)

### Community 179 - "fakeOps"
Cohesion: 0.28
Nodes (3): fakeOps, FileOps, Options

### Community 180 - ".__init__"
Cohesion: 0.36
Nodes (5): _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 182 - "Dirs"
Cohesion: 0.29
Nodes (5): Default(), Dirs, Resolve(), TestResolve(), TestSystemEndpoint()

### Community 183 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.29
Nodes (8): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness", 17.2 Native Quick Look (native app), quicklook()

### Community 184 - "BuildFavoritesSFL"
Cohesion: 0.32
Nodes (7): FixtureItem, BuildFavoritesSFL(), fixtureFavorites(), TestParseFavorites(), seedSFL(), writeJSONFile(), WriteTestFixtures()

### Community 185 - "UID"
Cohesion: 0.50
Nodes (4): KeyedArchiver, UID, sortedKeys(), toAny()

### Community 186 - "usageResult"
Cohesion: 0.39
Nodes (5): UsageNode, usageResp, usageResult, usageWalker, computeUsage()

### Community 187 - "15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight"
Cohesion: 0.29
Nodes (7): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight

### Community 188 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.29
Nodes (7): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 190 - "plistFragment"
Cohesion: 0.33
Nodes (6): marshalPlistXML(), parsePlistXML(), plistEscape(), plistFragment(), writePlistValue(), TestPlistRoundTrip()

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 195 - "jsNum"
Cohesion: 0.33
Nodes (3): jsNum, jn(), TestComputeMaskTable()

### Community 197 - "os.File"
Cohesion: 0.40
Nodes (3): actReadCapped(), TestEventLogRotation(), eventLog

### Community 198 - "Claude and other agents (MCP)"
Cohesion: 0.33
Nodes (6): Choose what agents can see, Claude and other agents (MCP), Models (Settings › Intelligence), Set it up, Strom Mind, What agents can do

### Community 199 - "4. API contract (JSON)"
Cohesion: 0.40
Nodes (5): 4. API contract (JSON), Endpoints, Entry object, Platform layer, Process flags

### Community 200 - "Use Strom from Claude and other agents (MCP)"
Cohesion: 0.40
Nodes (4): Choose what agents can see, Set it up, Use Strom from Claude and other agents (MCP), What agents can do

### Community 203 - "volumes_darwin.go"
Cohesion: 0.60
Nodes (3): isEjectableMount(), isHiddenMount(), mountFlags()

### Community 204 - "makeBigDir"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 208 - "11. v0.5 — "Feels like part of macOS": system language + Finder setup"
Cohesion: 0.50
Nodes (4): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, Bookmark

### Community 210 - "Run"
Cohesion: 0.50
Nodes (4): First launch and Gatekeeper, Privacy prompts, Run, Where Strom keeps its data

### Community 217 - "pickTree"
Cohesion: 0.67
Nodes (3): pickTree, treeFile, treePlace

## Knowledge Gaps
- **37 isolated node(s):** `strom`, `bxFix`, `mindFix`, `bxFix`, `fixture` (+32 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 830 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **80 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `API` connect `API` to `main.go`, `Settings`, `net/http.Request`, `testing.T`, `newFixture`, `job`, `badRequest`, `Entry`, `errMessage`, `rulesEngine`, `watchHub`, `Server`, `time.Time`, `mcp_filter.go`, `thumbs_test.go`, `Dirs`, `.actionsRun`, `bxFix`, `RegisterExtension`, `fixture`, `Tag`?**
  _High betweenness centrality (0.093) - this node is a cross-community bridge._
- **Are the 139 inferred relationships involving `main()` (e.g. with `_reset()` and `t_a11y_dialogs()`) actually correct?**
  _`main()` has 139 INFERRED edges - model-reasoned connections that need verification._
- **What connects `strom`, `bxFix`, `mindFix` to the rest of the system?**
  _37 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main.go` be split into smaller, more focused modules?**
  _Cohesion score 0.07657657657657657 - nodes in this community are weakly interconnected._
- **Why does `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` connect `badRequest` to `invalidate`, `Mind`, `Proposal`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `.nowMs`, `run`?**
  _High betweenness centrality (0.090) - this node is a cross-community bridge._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.03111111111111111 - nodes in this community are weakly interconnected._
- **Why does `conflict()` connect `errMessage` to `main.go`, `API`, `os.FileInfo`, `job`, `badRequest`, `native.js`?**
  _High betweenness centrality (0.082) - this node is a cross-community bridge._