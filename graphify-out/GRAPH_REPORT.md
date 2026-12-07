# Graph Report - wt-swift  (2026-12-05)

## Corpus Check
- 416 files · ~712,009 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 6970 nodes · 26847 edges · 238 communities (189 shown, 49 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 5473 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `1838aa20`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- chat_api_test.go
- main
- API
- net/http.Request
- testing.T
- mind.js
- newFixture
- Credentials
- newFix
- AppDelegate
- .GetSettings
- chat.js
- Proposal
- job
- Usage
- privacy_test.go
- String
- app.js
- Entry
- docs_screenshots.py
- mac-check.sh
- passageStore
- .Chat
- .Query
- go_pkg_strings
- .nowMs
- NativeExtractBridge
- main
- run
- normalizeSmart
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- New
- badRequest
- StromWebView
- ExtractPDFBytes
- NewService
- .serveMCPOnce
- chat_ondemand.go
- invalidate
- newMindFix
- TrashResult
- io.Reader
- toast
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbGet
- SaveJSON
- a11y
- watchHub
- Service
- applySettings
- go_pkg_path_filepath
- attach
- .actionsRun
- main.go
- LexicalVector
- onPane
- tools.js
- ollama_launch_test.go
- GardenDigest
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- time.Duration
- Mind
- Command
- navigate
- h
- smoke.py
- displayName
- treedata.js
- Tag
- look.test.js
- Strom
- native.js
- bplist.go
- watch_test.go
- .treeLearnedSave
- time.Time
- main
- privacy.go
- MovePathCtl
- ref_node_assert
- pilot.js
- draw
- 19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native
- ContinuityImporter
- extractWith
- openUsage
- openRules
- Keychain
- Read
- bindPane
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- Report
- api
- Settings
- go_pkg_errors
- Changelog
- Runner
- TestPanickingLoopIsRecoveredAndLogged
- auth.test.js
- icon
- treecam.js
- Server
- Node
- session
- ollamaManager
- context.Context
- dirPoller
- testModels
- PullRegistry
- fix
- rename_mask.go
- mask.test.js
- .step
- Settings
- StromNotifier
- time.Duration
- Building and releasing Strom
- 4. API contract (JSON)
- workQueue
- watchBackend
- FakeOllama
- metaData
- previewEntry
- createPage
- build
- lint.test.js
- Pilot
- nativeBridge
- copyTree
- errUnsupportedArchive
- Dirs
- animTo
- Hardware
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- kaDecoder
- fakeOps
- syncPlans
- ModelWarnings
- fakeFS
- decodeCharset
- WriteAtomic
- archIndex
- Strom privacy statement
- .tagsSet
- isMissingRoute
- PowerState
- tools.go
- fatmerge/main.go
- archNode
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- Cocoa
- .set
- regexp.Regexp
- theme.js
- live.js
- treeview.js
- LoadPolicy
- inotifyBackend
- t_mind_undo
- makeBigDir
- 21. v1.1.3 — Safety release (review of 1.1.2)
- 8. Strom Mind
- kqueueBackend
- t_mind_data
- nonTestAPI
- run
- pathGate
- parseMtree
- mcp/schema.go
- 20. v1.1 — Chat with your files (grounded answers with sources)
- refresh
- brResult
- Security policy
- openConnect
- .validateExternalLocked
- defaultsStore
- finder/xattr_darwin.go
- finder/xattr_linux.go
- 10. v0.4 — "Polish & robustness"
- Agents (MCP)
- StromDev
- stromFSEvents
- sseWriter
- t_quarantine
- mindModelError
- redirectTransport
- fmtSize
- setDropTarget
- ExitError
- usage-check.sh
- diag.js
- friendlyErr
- ChainError
- WriteError
- readError
- jsNum
- UnreadableError
- abortError
- TargetExistsError
- maskCtx
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- SetXattr
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `API` - 327 edges
2. `Mind` - 295 edges
3. `main()` - 181 edges
4. `writeJSON()` - 132 edges
5. `newFixture()` - 127 edges
6. `fail()` - 108 edges
7. `AppDelegate` - 100 edges
8. `newFix()` - 100 edges
9. `badRequest()` - 79 edges
10. `h()` - 76 edges

## Surprising Connections (you probably didn't know these)
- `9.2 Archive virtual paths` --references--> `Entry`  [INFERRED]
  docs/DESIGN.md → internal/fsapi/entry.go
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (238 total, 49 thin omitted)

### Community 0 - "chat_api_test.go"
Cohesion: 0.16
Nodes (27): jsonMember, linkReq, rootsResp, detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig() (+19 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (80): main(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view(), mind_reload(), mind_status() (+72 more)

### Community 2 - "API"
Cohesion: 0.03
Nodes (41): RedactWriter, 12.4 Engine lifecycle and diagnostics (1.2.0, AD-4; `lifecycle.go`, `internal/fsapi/lifecycle.go`, `internal/safego`, `internal/fsapi/diagnostics_status.go`), Action, agentPackEntry, API, finderState, lifeState, Pin (+33 more)

### Community 3 - "net/http.Request"
Cohesion: 0.08
Nodes (37): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), allow(), init(), decode(), decodeLimit(), fail(), withErrCode(), writeErr() (+29 more)

### Community 4 - "testing.T"
Cohesion: 0.03
Nodes (130): bxActions, bxExit, bxFix, bxRun, bxSSE, mcpFixture, TestStopExternalNeverKillsByNameB11(), TestRedact() (+122 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (108): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), afterDataChange(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask() (+100 more)

### Community 6 - "newFixture"
Cohesion: 0.03
Nodes (121): arcEnt, errResp, jobStart, fakeOllama(), TestAIAppleBridgeRoutes(), TestAIGardenRouteAndMCPPolicy(), TestAIModelsAndPullRoutes(), TestAIOllamaStartStopRoutes() (+113 more)

### Community 8 - "Credentials"
Cohesion: 0.05
Nodes (50): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), 3. Security, authSetup, codeResp, Credential, Credentials, credInfo, mcpRoute (+42 more)

### Community 9 - "newFix"
Cohesion: 0.03
Nodes (122): chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), chatFixAt(), TestChatExtractiveAndFallbacks(), TestChatModelCloudGatingAndHistory() (+114 more)

### Community 10 - "AppDelegate"
Cohesion: 0.05
Nodes (8): 1.2.0 — Trust (security and architecture; small Swift changes), AppDelegate, .appVersion, .logPath, stopEngineProcess(), StromServerInfo, .current, Info

### Community 11 - ".GetSettings"
Cohesion: 0.08
Nodes (16): containsStr(), plural(), TestSymlinkedRoot(), decayWeight(), nameHash(), newAgg(), newLearnState(), PrivacyLabel() (+8 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.05
Nodes (34): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), OpObserver, RegisterOpObserver(), cloneProposal(), mergeableNames(), mergeKey(), mergeTokens(), splitLegal() (+26 more)

### Community 14 - "job"
Cohesion: 0.05
Nodes (50): job, JobCounts, jobDecision, jobManager, jobReq, JobResult, jobUndo, movePair (+42 more)

### Community 15 - "Usage"
Cohesion: 0.05
Nodes (24): Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest, ChatResponse (+16 more)

### Community 16 - "privacy_test.go"
Cohesion: 0.23
Nodes (21): TestPrivacyHardLinkDoesNotLeak(), NewPrivacy(), BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault(), newFakeFS(), TestPrivacyCaseInsensitiveVolumeG104() (+13 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.06
Nodes (58): ancestors(), api(), ApiError, applyThumb(), buildNav(), checkRestart(), collapseBreadcrumb(), collapseNode() (+50 more)

### Community 19 - "Entry"
Cohesion: 0.05
Nodes (43): branchEntry, Entry, entrySorter, FinderSavedSearch, infoResp, listResp, searchResp, SmartFolder (+35 more)

### Community 20 - "docs_screenshots.py"
Cohesion: 0.05
Nodes (19): make_home(), office(), pdf(), png(), sized(), text(), serve(), main() (+11 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (55): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+47 more)

### Community 22 - "passageStore"
Cohesion: 0.04
Nodes (48): 21.9 Strom Mind data controls (internal/mind/o_datacontrols.go, o_backup.go, internal/fsapi/mind_data.go), init(), ForDir(), NewBM25(), sortHits(), TestBM25(), newRobustState(), newWorkQueue() (+40 more)

### Community 23 - ".Chat"
Cohesion: 0.05
Nodes (51): 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp), 21.7 Window (web/static), Chat history, Index, MCP tools (15 tools now; the two new ones are listed after `strom_open`), Native PDF bridge (for the Swift shell; mirrors the Apple bridge), `POST /api/mind/chat` (+43 more)

### Community 24 - ".Query"
Cohesion: 0.17
Nodes (8): typeRank(), firstVis(), monthGroups(), ClusterInfo, Count, EntityPage, Group, TreeNode

### Community 25 - "go_pkg_strings"
Cohesion: 0.14
Nodes (10): exitErr, HTTPError, Runner, codedError, pickTree, treeFile, treePlace, signalGroup() (+2 more)

### Community 26 - ".nowMs"
Cohesion: 0.09
Nodes (12): jaccard(), walkTarget(), aliasKey(), decaying(), srcRank(), symmetric(), TestUndoClusterNewAndExisting(), TestUndoLinkToExistingEntityRestoresPrevious() (+4 more)

### Community 27 - "NativeExtractBridge"
Cohesion: 0.15
Nodes (7): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), Collector, .isFinished, ExtractJob, NativeExtractBridge, Outcome, PageText

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "run"
Cohesion: 0.10
Nodes (38): addPins(), cloudAction(), computeFolderSizes(), copyText(), currentPins(), drop(), ejectableVolume(), ejectTarget() (+30 more)

### Community 30 - "normalizeSmart"
Cohesion: 0.16
Nodes (16): Workspace, WorkspacePane, WorkspaceTab, wsResp, normalizeSmart(), smartKindKnown(), validateSmartSetting(), cleanJSONErr() (+8 more)

### Community 31 - "Service"
Cohesion: 0.07
Nodes (30): AskQuery, AskVocabulary, ChatRequestSpec, GardenSummary, healthCache, KeyStore, Meta, Overview (+22 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.09
Nodes (22): 10. Automation, 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window (+14 more)

### Community 34 - "newRulesFix"
Cohesion: 0.08
Nodes (36): rulesFix, TestFRuleCloudOnlyCompressExtract(), TestRuleProposePlace(), TestQA2QuarantineBsdtarAndOpen(), cond(), newRulesFix(), newRulesFixIn(), rulesZip() (+28 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (13): FlippedView, .isFlipped, NativeChrome, Glass, liquid, off, vibrancy, .hasGlassView (+5 more)

### Community 36 - "New"
Cohesion: 0.11
Nodes (9): method(), New(), archiveFormatOf(), errArchive(), parseArchivePath(), supportedArchive(), looksBinary(), RawContentType() (+1 more)

### Community 37 - "badRequest"
Cohesion: 0.05
Nodes (56): brItem, brPlan, CloseHook, Extension, mindOps, badRequest(), codeForStatus(), decodeBulk() (+48 more)

### Community 38 - "StromWebView"
Cohesion: 0.11
Nodes (3): FileDragSource, StromWebView, .pendingDragPaths

### Community 39 - "ExtractPDFBytes"
Cohesion: 0.08
Nodes (30): applyDifferences(), ascii85Decode(), asciiHex(), beInt(), dictInt(), dictValue(), ExtractPDFBytes(), glyphRune() (+22 more)

### Community 40 - "NewService"
Cohesion: 0.12
Nodes (19): Options, Runner, darwinSvc(), probeHome(), TestFFavoritesMissingFolderReported(), TestFFavoritesNewestDecodableWins(), TestFFavoritesRenamedFileListed(), TestFFavoritesUndecodableAndPermission() (+11 more)

### Community 41 - ".serveMCPOnce"
Cohesion: 0.15
Nodes (12): MCPPolicy, mcpScope, LevelFromMap(), looksAbsPath(), mcpFilterValue(), mcpFirstHidden(), mcpScrub(), newMCPScope() (+4 more)

### Community 42 - "chat_ondemand.go"
Cohesion: 0.05
Nodes (46): bm25Tokens(), HighlightTerms(), allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte() (+38 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "newMindFix"
Cohesion: 0.05
Nodes (41): canaryFix, mindFix, p1Agent, p1Backend, p1Exchange, p1Session, sseFrame, streamingOllama (+33 more)

### Community 45 - "TrashResult"
Cohesion: 0.06
Nodes (19): fakePlatform, finderLikePlatform, nonRestorable, nonTestPlatform, Options, replaceResult, pathPresent(), finderTrash() (+11 more)

### Community 46 - "io.Reader"
Cohesion: 0.14
Nodes (26): ctlReader, readCloser, readTagger, toolsCtxReader, collapseSpace(), headingLoc(), htmlSegments(), markdownSegments() (+18 more)

### Community 47 - "toast"
Cohesion: 0.17
Nodes (25): check(), fallbackToast(), field(), fmtDate(), has(), hook(), openHistory(), doUndo() (+17 more)

### Community 48 - "mustSettings"
Cohesion: 0.07
Nodes (58): mindGarden, MindModels, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+50 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.09
Nodes (13): 19.17 Native as built (v1.0, Swift shell), Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription (+5 more)

### Community 51 - "v08_test.go"
Cohesion: 0.06
Nodes (38): fixture, JobConflict, JobView, textResp, tiffBO, tiffBuilder, tiffTag, undoListResp (+30 more)

### Community 52 - "thumbGet"
Cohesion: 0.17
Nodes (18): downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient(), thumbDims(), tiffOrientation(), decodeResp() (+10 more)

### Community 53 - "SaveJSON"
Cohesion: 0.14
Nodes (35): 12.1 Settings — Apple HIG, TestPrivacyRecoversFromBackup(), cleanTemps(), IssueOf(), BackupPath(), copyFile(), corruptCopies(), corruptKey() (+27 more)

### Community 54 - "a11y"
Cohesion: 0.12
Nodes (32): a11y(), ai_save(), ai_settings(), ask_chat(), chat_ready(), japi(), last_turn(), learn_days() (+24 more)

### Community 55 - "watchHub"
Cohesion: 0.13
Nodes (10): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, watchHub (+2 more)

### Community 56 - "Service"
Cohesion: 0.07
Nodes (41): FavCandidate, FavDiag, FixtureItem, Prefs, rawFavorite, Service, Snapshot, candidateNames() (+33 more)

### Community 57 - "applySettings"
Cohesion: 0.16
Nodes (18): applyIconSize(), applySettings(), finderPref(), loadSettings(), migrateLocalSettings(), openSortMenu(), openViewMenu(), reloadSettings() (+10 more)

### Community 58 - "go_pkg_path_filepath"
Cohesion: 0.15
Nodes (23): ckResult, createReq, httpError, opResp, opResult, pickRoots, place, section (+15 more)

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - ".actionsRun"
Cohesion: 0.21
Nodes (13): actRun, actArgBytes(), actExec(), actInterpreter(), actLookPath(), actMergeSelect(), actPathsFromText(), actPerFile() (+5 more)

### Community 61 - "main.go"
Cohesion: 0.09
Nodes (20): RejectedError, claudeResp, cmpReq, credKey, diagReq, DiagStore, Handshake, License (+12 more)

### Community 62 - "LexicalVector"
Cohesion: 0.08
Nodes (11): recModels, hash32(), LexicalVector(), tokenWeight(), isSymlink(), errModels, fakeModels, flakyModels (+3 more)

### Community 63 - "onPane"
Cohesion: 0.10
Nodes (43): 17.12 Frontend as built (v0.8, web UI), activatePane(), applyDualLayout(), assignPaneIds(), cancelAddress(), closeTab(), commandList(), currentArea() (+35 more)

### Community 64 - "tools.js"
Cohesion: 0.10
Nodes (41): actionIcon(), actionsFor(), applicable(), applyMask(), blockedReason(), closeModal(), computeRename(), confirmDlg() (+33 more)

### Community 65 - "ollama_launch_test.go"
Cohesion: 0.17
Nodes (25): fakeLauncher, fakeProc, ollamaAt, OllamaStatus, sysLocaleCache, freeAddr(), launchService(), serveOllamaAt() (+17 more)

### Community 66 - "GardenDigest"
Cohesion: 0.14
Nodes (12): 21.2 Privacy evaluator and provider locality (internal/ai), max64(), dateOf(), newProvenance(), trimEntity(), DigestCluster, DigestDecision, DigestFolder (+4 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.11
Nodes (5): experimental(), MainMenu, MenuCommand, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.15
Nodes (22): cancelConflictJob(), cfCard(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs() (+14 more)

### Community 70 - "time.Duration"
Cohesion: 0.15
Nodes (10): countingSource, GardenEntity, Gardener, GardenProposal, GardenRun, GardenSource, gardenProblem(), GardenSchema() (+2 more)

### Community 71 - "Mind"
Cohesion: 0.04
Nodes (31): Implementation notes, deviations and tests, mindState, TestChunkSegments(), normalizeText(), PassageExtractable(), backoff(), isModelFailure(), TestBackoff() (+23 more)

### Community 72 - "Command"
Cohesion: 0.08
Nodes (27): Spec, qlState, serveDetached(), buildEnv(), Command(), Find(), find(), isExecutable() (+19 more)

### Community 73 - "navigate"
Cohesion: 0.14
Nodes (25): addRecent(), announce(), applyColumnWidths(), applyNav(), applyPreviewVisibility(), closeResultView(), filterFn(), goUp() (+17 more)

### Community 74 - "h"
Cohesion: 0.21
Nodes (31): copyText(), h(), maybe(), openAbout(), fill(), openSettings(), checkbox(), copyable() (+23 more)

### Community 75 - "smoke.py"
Cohesion: 0.09
Nodes (26): base_config(), free_port(), host_has_ollama(), kill_fakes(), kill_pid(), calls_of(), iapi(), instance() (+18 more)

### Community 76 - "displayName"
Cohesion: 0.13
Nodes (27): closeInfo(), closeMenu(), closeMenus(), closeSub(), displayName(), fillMenu(), folderIcon(), loadChildren() (+19 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "Tag"
Cohesion: 0.17
Nodes (23): Tag, finderResp, tagsResp, FuzzBplist(), TestKnownTags(), TestReadWriteTags(), TestTagCodec(), xattrDir() (+15 more)

### Community 79 - "look.test.js"
Cohesion: 0.08
Nodes (11): assert, El, fs, INFO, page(), path, STATIC, test (+3 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "bplist.go"
Cohesion: 0.07
Nodes (40): bpReader, Dict, KeyedArchiver, Set, UID, URLString, savedSearch, encCount() (+32 more)

### Community 83 - "watch_test.go"
Cohesion: 0.13
Nodes (17): watchTest, TestWatchInternalSubscription(), openFDs(), TestWatchInotifyReleasesWatches(), changedFor(), countType(), newWatchTest(), TestWatchActivity() (+9 more)

### Community 84 - ".treeLearnedSave"
Cohesion: 0.27
Nodes (6): treeLearned, treeSlot, EnsurePrivateDir(), SecureAppSupport(), TestSecureAppSupport(), WriteFileAtomic()

### Community 85 - "time.Time"
Cohesion: 0.05
Nodes (29): fakeServer, LoadPolicy, recorded, testClock, actShortcutsCache, evHub, handoverState, mcpGuards (+21 more)

### Community 86 - "main"
Cohesion: 0.05
Nodes (53): LogWriter, privateConfigDir(), resolveConfigDir(), TestResolveConfigDir(), FinderNewWindowFunc, TestLogWriterRotation(), OpenLog(), ExpandPath() (+45 more)

### Community 87 - "privacy.go"
Cohesion: 0.14
Nodes (15): folderID, FolderLevel, fsOps, match, parentEntry, Privacy, PrivacyInfo, privSnap (+7 more)

### Community 88 - "MovePathCtl"
Cohesion: 0.08
Nodes (36): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), TestNoProcessStartOutsideExecx(), TestFCloudOnlyNeverRead(), TestFRuleCloudOnlyHandledAfterDownload(), TestCloudField(), TestCrossDeviceMoveChecks(), TestRestoreFromTrashRemovesTrashinfo(), forceCrossDevice() (+28 more)

### Community 89 - "ref_node_assert"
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

### Community 94 - "extractWith"
Cohesion: 0.10
Nodes (35): actReadCapped(), openRegular(), extractKind(), extractWith(), extractOffice(), readLimited(), runGoExtractor(), segsLen() (+27 more)

### Community 95 - "openUsage"
Cohesion: 0.26
Nodes (20): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+12 more)

### Community 96 - "openRules"
Cohesion: 0.25
Nodes (23): openRules(), actRow(), changed(), condRow(), confirmDiscard(), ensureIphoneInbox(), load(), newFrom() (+15 more)

### Community 97 - "Keychain"
Cohesion: 0.08
Nodes (15): FileKeys, Keychain, LogEntry, LogFilter, StdinRunner, TransLog, addCommand(), NewKeychain() (+7 more)

### Community 98 - "Read"
Cohesion: 0.07
Nodes (49): Client, Instance, TestPrivateConfigPlainLaunchForwards(), TestShellModeHonoursStromConfig(), Forward(), NewClient(), Path(), pidAlive() (+41 more)

### Community 99 - "bindPane"
Cohesion: 0.13
Nodes (25): actionsSub(), bindFilter(), bindPane(), canPaste(), checkPasteboard(), copyPathSub(), emitSelection(), entryOf() (+17 more)

### Community 100 - "main"
Cohesion: 0.18
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.08
Nodes (25): 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.4 Folder rules (backend engine + Tools UI), 16.5 Dock menu, global hotkey, Finder folder (+17 more)

### Community 103 - "Report"
Cohesion: 0.23
Nodes (9): Clear(), key(), ReadOnly(), Report(), shortName(), TestReportAndClear(), entry, Issue (+1 more)

### Community 104 - "api"
Cohesion: 0.17
Nodes (26): api(), entryIcon(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash(), runVerify() (+18 more)

### Community 105 - "Settings"
Cohesion: 0.11
Nodes (20): ChatSettings, GardenerSettings, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig, Route, Schema (+12 more)

### Community 106 - "go_pkg_errors"
Cohesion: 0.19
Nodes (8): ArchivedObject, MutableData, UUIDBytes, main(), render(), roundRect(), shade(), rgba

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "TestPanickingLoopIsRecoveredAndLogged"
Cohesion: 0.12
Nodes (20): TestPanickingBackgroundLoopIsRecovered(), addLocked(), clip(), Degraded(), Errors(), handle(), IsDegraded(), Note() (+12 more)

### Community 111 - "auth.test.js"
Cohesion: 0.09
Nodes (10): assert, fs, path, STATIC, test, assert, fs, path (+2 more)

### Community 112 - "icon"
Cohesion: 0.16
Nodes (22): btn(), commandGroup(), fmtMs(), fold(), fuzzy(), icon(), keycaps(), openActionOutput() (+14 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "Server"
Cohesion: 0.20
Nodes (9): maskVector, maskVectorMeta, decodeParams(), errf(), validID(), inMsg, outMsg, rpcError (+1 more)

### Community 115 - "Node"
Cohesion: 0.06
Nodes (32): containsFold(), cloneEvidence(), cloneNode(), ctxRank(), nameOf(), round3(), edgeKey(), extFamily() (+24 more)

### Community 116 - "session"
Cohesion: 0.17
Nodes (8): startSession(), NewServer(), Backend, fakeCall, fakeMind, resp, session, toolResult

### Community 117 - "ollamaManager"
Cohesion: 0.06
Nodes (16): noLauncher, OllamaInstall, OllamaLauncher, ollamaManager, OllamaProcess, sysProcess, SystemLauncher, isDefaultOllamaHost() (+8 more)

### Community 118 - "context.Context"
Cohesion: 0.05
Nodes (35): ModelInfo, Result, fakeRun, bxDup, dupFile, dupGroup, ExecRunner(), execStdin() (+27 more)

### Community 119 - "dirPoller"
Cohesion: 0.22
Nodes (6): dirPoller, fseventsBatch, fseventsWatcher, pollSig, dirSignature(), TestDirPollerSkipsBigDirs()

### Community 120 - "testModels"
Cohesion: 0.18
Nodes (7): ChatMessage, ChatModels, ChatStep, extractModels, fakeChat, histModels, testModels

### Community 121 - "PullRegistry"
Cohesion: 0.12
Nodes (12): pull, PullProgress, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName(), emlBody() (+4 more)

### Community 122 - "fix"
Cohesion: 0.12
Nodes (4): fix, learnEvent, learnFolder, learnState

### Community 123 - "rename_mask.go"
Cohesion: 0.19
Nodes (21): maskEntry, MaskOptions, maskResult, MaskRow, compileFind(), computeMask(), jsCased(), jsCaseIgnorable() (+13 more)

### Community 124 - "mask.test.js"
Cohesion: 0.18
Nodes (8): assert, fs, page, path, sink(), test, { vectors }, vm

### Community 125 - ".step"
Cohesion: 0.03
Nodes (61): ChangeHook, compiledRule, Rule, RuleAction, ruleBaseline, ruleCond, RuleCondition, ruleExec (+53 more)

### Community 126 - "Settings"
Cohesion: 0.12
Nodes (12): fileStore, settingKind, Settings, settingSpec, SettingsStore, checkUnknownValue(), effectiveSettings(), normalizeSetting() (+4 more)

### Community 127 - "StromNotifier"
Cohesion: 0.13
Nodes (5): 14. v0.5 — Native macOS app (Swift shell), StromNotificationDelegate, StromNotifier, .supported, UserNotifications

### Community 128 - "time.Duration"
Cohesion: 0.08
Nodes (21): Anthropic, HardwareProbe, httpBase, OpenAI, Options, PowerProbe, TimeoutError, NewAnthropic() (+13 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "4. API contract (JSON)"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 131 - "workQueue"
Cohesion: 0.14
Nodes (5): rootOffline(), rootReachable(), QueueStatus, Status, workQueue

### Community 132 - "watchBackend"
Cohesion: 0.30
Nodes (12): editWatcher, watchBackend, newWatchBackend(), newEditWatcher(), newEditWatcher(), newWatchBackend(), newWatchBackend(), newDirPoller() (+4 more)

### Community 133 - "FakeOllama"
Cohesion: 0.12
Nodes (7): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json()

### Community 134 - "metaData"
Cohesion: 0.10
Nodes (18): exifInfo, metaData, MetaItem, metaResp, ruleItem, tiffEntry, tiffReader, parseExifTime() (+10 more)

### Community 135 - "previewEntry"
Cohesion: 0.24
Nodes (14): appendMarked(), markPassageIn(), passageTermsRe(), previewCurrent(), previewEntry(), previewKind(), previewMulti(), pvEl() (+6 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "lint.test.js"
Cohesion: 0.14
Nodes (12): assert, codeOnly(), DIRS, findAll(), fs, lineOf(), pages, path (+4 more)

### Community 140 - "nativeBridge"
Cohesion: 0.20
Nodes (4): nativeBridge, NativeJob, NativeResult, fakeNative

### Community 141 - "copyTree"
Cohesion: 0.22
Nodes (8): copyFile(), copyTree(), CopyTreeReport(), topExists(), unwrapAbort(), CopyXattrs(), CopyControl, copyState

### Community 142 - "errUnsupportedArchive"
Cohesion: 0.17
Nodes (10): bsdtarReader, capReader, bsdtarError(), bsdtarExtract(), bsdtarExtractCtx(), bsdtarOpen(), bsdtarPath(), globEscape() (+2 more)

### Community 143 - "Dirs"
Cohesion: 0.29
Nodes (5): Dirs, Default(), Resolve(), TestResolve(), TestSystemEndpoint()

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "Hardware"
Cohesion: 0.27
Nodes (7): Hardware, StaticProbe, SystemProbe, procMemTotal(), sysctlInt(), TierFor(), TestTierSelection()

### Community 146 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.22
Nodes (9): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+1 more)

### Community 147 - "kaDecoder"
Cohesion: 0.16
Nodes (12): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf(), xmlText() (+4 more)

### Community 149 - "syncPlans"
Cohesion: 0.11
Nodes (21): bxCmp, cmpItem, cmpState, SyncItem, syncPair, syncPlanResp, syncPlans, syncSnapshot (+13 more)

### Community 150 - "ModelWarnings"
Cohesion: 0.33
Nodes (6): anthropicLifecycle, ModelWarning, anthropicStatus(), dateSuffix(), ModelWarnings(), TestModelWarnings()

### Community 151 - "fakeFS"
Cohesion: 0.14
Nodes (3): fakeFS, fakeInfo, fnode

### Community 152 - "decodeCharset"
Cohesion: 0.28
Nodes (9): charsetReader(), consume(), cp1252Rune(), decodeCharset(), decodeCP1252(), decodeText(), decodeUTF16(), init() (+1 more)

### Community 153 - "WriteAtomic"
Cohesion: 0.14
Nodes (17): 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 3. Unfinished parts: finish or remove, 4. Extensions that fit the philosophy, 5. Owner decisions (+9 more)

### Community 154 - "archIndex"
Cohesion: 0.21
Nodes (8): archCache, archIndex, archRef, decodeCP437(), errTooManyEntries(), newArchIndex(), normalizeMemberName(), parseArchive()

### Community 155 - "Strom privacy statement"
Cohesion: 0.17
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 156 - ".tagsSet"
Cohesion: 0.43
Nodes (4): tagsReq, init(), tagErr(), tagsResponse()

### Community 157 - "isMissingRoute"
Cohesion: 0.52
Nodes (6): isMissingRoute(), isNotFound(), TestHTTPBackendErrors(), resourceErr(), mindGet(), toolErrText()

### Community 158 - "PowerState"
Cohesion: 0.33
Nodes (6): PowerState, staticPower, SystemPower, ParsePower(), runOut(), TestLoadPolicy()

### Community 159 - "tools.go"
Cohesion: 0.14
Nodes (29): withIdempotencyKey(), resourceURI(), allPaths(), asObject(), chatScopeArg(), compactPassages(), entityNames(), fileFrom() (+21 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "archNode"
Cohesion: 0.17
Nodes (8): archNode, mtreeEntry, archVPath(), extractPerm(), skipOnExtract(), skippable(), archParent(), nonRegular()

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
Cohesion: 0.12
Nodes (14): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, CapBuffer, bmWriter, Bookmark, BookmarkSpec, BuildBookmark() (+6 more)

### Community 166 - "Cocoa"
Cohesion: 0.20
Nodes (7): AVFoundation, Carbon.HIToolbox, Cocoa, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 167 - ".set"
Cohesion: 0.25
Nodes (3): pollBackend, equalStrings(), startFSEvents()

### Community 168 - "regexp.Regexp"
Cohesion: 0.40
Nodes (4): jsExpand(), replaceAll(), plistEscape(), writePlistValue()

### Community 169 - "theme.js"
Cohesion: 0.33
Nodes (8): mode(), apply(), applyFrame(), eachMediaRule(), frames(), api, mediaFor(), set()

### Community 170 - "live.js"
Cohesion: 0.29
Nodes (6): clickAt(), note(), pilot(), send(), toPaths(), wheel()

### Community 171 - "treeview.js"
Cohesion: 0.33
Nodes (7): addButton(), ask(), btn(), inApp(), onKey(), open(), shut()

### Community 174 - "t_mind_undo"
Cohesion: 0.48
Nodes (5): t_mind_undo(), accept(), click(), wait(), why()

### Community 175 - "makeBigDir"
Cohesion: 0.50
Nodes (4): BenchmarkList20k(), BenchmarkListDir20k(), makeBigDir(), TestListLargeDirUnderOneSecond()

### Community 176 - "21. v1.1.3 — Safety release (review of 1.1.2)"
Cohesion: 0.22
Nodes (7): 21.1 Tooling (scripts), 21.3 Content gates (internal/platform, internal/mind), 21.5 Proposal safety (internal/mind proposals, m_*.go), 21.8 Verification and what moved to 1.2.0, 21. v1.1.3 — Safety release (review of 1.1.2), 0. Status, MergeUndo

### Community 177 - "8. Strom Mind"
Cohesion: 0.29
Nodes (7): 8. Strom Mind, Forget a folder, delete Strom Mind data, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 180 - "nonTestAPI"
Cohesion: 0.26
Nodes (10): fakeCall, fakeRunner, appleScriptString(), nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable() (+2 more)

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 183 - "parseMtree"
Cohesion: 0.83
Nodes (4): mtreeUnvis(), parseMtree(), TestParseMtree(), FuzzMtree()

### Community 185 - "mcp/schema.go"
Cohesion: 0.23
Nodes (12): TestSchemaValidate(), arr(), boolp(), enum(), integer(), intp(), nonEmpty(), num() (+4 more)

### Community 186 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.25
Nodes (8): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20. v1.1 — Chat with your files (grounded answers with sources)

### Community 187 - "refresh"
Cohesion: 0.15
Nodes (35): 19.16 Frontend as built (v1.0, web UI), afterMutation(), afterUndo(), cancelRename(), commitRename(), compressSelection(), connectEvents(), createNew() (+27 more)

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 193 - "openConnect"
Cohesion: 0.62
Nodes (7): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), saveRecentServers()

### Community 194 - ".validateExternalLocked"
Cohesion: 0.11
Nodes (15): TestBareYears(), isBareYear(), newGraph(), validEntityType(), TestDecayAndPrune(), humanSize(), renderContextMD(), sprintfErr() (+7 more)

### Community 195 - "defaultsStore"
Cohesion: 0.22
Nodes (8): defaultsError, defaultsStore, marshalPlistXML(), parsePlistXML(), plistFragment(), defaultsWriteArgs(), isDefaultsNotFound(), TestPlistRoundTrip()

### Community 196 - "finder/xattr_darwin.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 198 - "finder/xattr_linux.go"
Cohesion: 0.70
Nodes (4): getxattr(), mapXattrErr(), removexattr(), setxattr()

### Community 199 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 208 - "fmtSize"
Cohesion: 0.20
Nodes (14): ariaLabel(), fetchVisibleTags(), fmtSize(), isCut(), locLabel(), markCutAll(), paintTags(), rowHtml() (+6 more)

### Community 209 - "setDropTarget"
Cohesion: 0.24
Nodes (13): canDropInto(), clearNativeDrag(), dragFolders(), dropTargetFrom(), end(), endDrag(), exit(), nativeTargetAt() (+5 more)

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 219 - "jsNum"
Cohesion: 0.18
Nodes (8): jsNum, jsNumberString(), jn(), sp(), TestComputeMaskConflicts(), TestComputeMaskTable(), TestMaskRename(), TestJSNumberString()

### Community 223 - "maskCtx"
Cohesion: 0.33
Nodes (9): maskCtx, formatDuration(), applyMask(), maskMetaToken(), maskMetaValue(), maskToken(), pad2(), substrSpec() (+1 more)

### Community 230 - "SetXattr"
Cohesion: 0.39
Nodes (7): TestIndexExcludedFromTimeMachine(), ApplyQuarantine(), GetXattr(), Quarantine(), SetXattr(), TestCopyXattrsBestEffort(), XattrSupported()

## Knowledge Gaps
- **32 isolated node(s):** `.appVersion`, `.logPath`, `.current`, `AVFoundation`, `Vision` (+27 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 862 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **49 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `net/http.Request`, `Strom — Explorer-style file manager for macOS`, `Proposal`, `AppleModelBridge`, `refresh`, `Service`?**
  _High betweenness centrality (0.114) - this node is a cross-community bridge._
- **What connects `.appVersion`, `.logPath`, `.current` to the rest of the system?**
  _32 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.031246094238220223 - nodes in this community are weakly interconnected._
- **Why does `Mind` connect `Mind` to `chat_api_test.go`, `time.Duration`, `net/http.Request`, `workQueue`, `.GetSettings`, `Proposal`, `passageStore`, `.Chat`, `.Query`, `.nowMs`, `chat_ondemand.go`, `newMindFix`, `mustSettings`, `LexicalVector`, `.validateExternalLocked`, `time.Time`, `Node`, `fix`, `.step`?**
  _High betweenness centrality (0.101) - this node is a cross-community bridge._
- **Should `API` be split into smaller, more focused modules?**
  _Cohesion score 0.03272526257600884 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `refresh` to `FakeOllama`, `navigate`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `run`, `onPane`?**
  _High betweenness centrality (0.097) - this node is a cross-community bridge._
- **Should `net/http.Request` be split into smaller, more focused modules?**
  _Cohesion score 0.07517464289438015 - nodes in this community are weakly interconnected._