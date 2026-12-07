# Graph Report - wt-gr  (2026-12-07)

## Corpus Check
- 507 files · ~850,290 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 9 file(s) not represented in the graph (top: (none) 6, .pbxproj 1, .xcworkspacedata 1)

## Summary
- 7922 nodes · 32518 edges · 250 communities (205 shown, 45 thin omitted)
- Extraction: 80% EXTRACTED · 20% INFERRED · 0% AMBIGUOUS · INFERRED: 6651 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `e655b1ec`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- mind_data.go
- main
- API
- net/http.Request
- bxNew
- mind.js
- newFixture
- fsapi.Credentials
- newFix
- AppDelegate
- purgeSel
- chat.js
- Proposal
- .runExtract
- context.Context
- privacy_test.go
- String
- app.js
- Entry
- docs_screenshots.py
- mac-check.sh
- sortedKeys
- .Chat
- os.FileInfo
- go_pkg_strings
- Graph
- NativeExtractBridge
- main
- run
- .Settings
- Service
- frame
- Strom user guide
- newRulesFix
- NativeChrome
- New
- badRequest
- StromWebView
- extract_pdf.go
- testing.T
- .serveMCPOnce
- within
- invalidate
- newMindFix
- Test
- io.Reader
- has
- mustSettings
- AppleModelBridge
- QuickLookController
- v08_test.go
- thumbGet
- LoadJSON
- open_chat
- watchHub
- Service
- closeMenus
- go_pkg_errors
- attach
- actExec
- main.go
- .Allowed
- onPane
- tools.js
- NewTest
- .Entities
- 17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility
- Updates
- onJobEvent
- fakeServer
- Mind
- Command
- job
- h
- smoke.py
- displayName
- treedata.js
- tags.go
- look.test.js
- Strom
- native.js
- MarshalBplist
- newWatchTest
- newCanaryFix
- time.Time
- main
- Privacy
- fwrite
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
- New
- main
- tree.js
- Strom — Explorer-style file manager for macOS
- Report
- api
- Settings
- go_pkg_fmt
- Changelog
- Runner
- TestPanickingLoopIsRecoveredAndLogged
- ReadTags
- auth.test.js
- openDuplicates
- treecam.js
- Server
- Node
- session
- ollama_launch_test.go
- brJournal
- dirPoller
- ChatStep
- PullRegistry
- thumbs.test.js
- rename_mask.go
- undo.test.js
- rulesEngine
- Settings
- StromNotifier
- time.Duration
- Building and releasing Strom
- 4. API contract (JSON)
- passageStore
- Go
- FakeOllama
- parseTIFFExif
- previewEntry
- createPage
- build
- lint.test.js
- Pilot
- instanceBackend
- CopyControl
- CopyTreeCtl
- Dirs
- animTo
- TrashResult
- 9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation
- kaDecoder
- Write
- cmpItem
- ModelWarnings
- fakeFS
- Favorite
- Strom — reimplementation plan after the 1.1.2 review
- StagingJournal
- Strom privacy statement
- .step
- sync_case_test.go
- connectEvents
- tools.go
- fatmerge/main.go
- archIndex
- Contributing to Strom
- openRename
- Experimental features
- ParseBookmark
- NewService
- .set
- regexp.Regexp
- theme.js
- live.js
- treeview.js
- LoadPolicy
- inotifyBackend
- t_mind_undo
- UID
- metaData
- 8. Strom Mind
- kqueueBackend
- t_mind_data
- nonTestAPI
- run
- pathGate
- platform/xattr_darwin.go
- mcp/schema.go
- 20. v1.1 — Chat with your files (grounded answers with sources)
- refresh
- .parentOf
- Security policy
- newBuildTree
- runAction
- run
- openConnect
- openModal
- NewSettings
- loadPrivacyView
- net/url.Values
- main
- 10. v0.4 — "Polish & robustness"
- Agents (MCP)
- StromDev
- stromFSEvents
- sseWriter
- t_quarantine
- mindModelError
- redirectTransport
- bindPane
- setDropTarget
- ExitError
- usage-check.sh
- diag.js
- Client
- friendlyErr
- ChainError
- WriteError
- paths.test.js
- readError
- jsNum
- UnreadableError
- abortError
- TargetExistsError
- pad2
- mergeClaudeConfig
- p1Session
- ruleItem
- fetch-sparkle.sh
- homebrew-cask.sh
- install-cli.sh
- connect.test.js
- runSearch
- .close
- mkicon.go
- appdirs.LogWriter
- .decode
- 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules
- rename_race_test.go
- Group
- strom
- README.md

## God Nodes (most connected - your core abstractions)
1. `Mind` - 366 edges
2. `API` - 346 edges
3. `main()` - 181 edges
4. `newFixture()` - 166 edges
5. `newFix()` - 152 edges
6. `writeJSON()` - 132 edges
7. `fail()` - 108 edges
8. `AppDelegate` - 101 edges
9. `bxNew()` - 90 edges
10. `badRequest()` - 80 edges

## Surprising Connections (you probably didn't know these)
- `19.18 Learned working folders (1.1.2, internal/mind/learn.go)` --references--> `navigate()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `15.6 As built / review notes (v0.6.0)` --references--> `refresh()`  [INFERRED]
  docs/DESIGN.md → web/static/app.js
- `17.9 Accessibility & keyboard (quality pass)` --references--> `confirmDlg()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `9.7 Frontend module split and hook interface (v0.3)` --references--> `actionsFor()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js
- `15.3 macOS integration` --references--> `recentServers()`  [INFERRED]
  docs/DESIGN.md → web/static/tools.js

## Import Cycles
- 2-file cycle: `internal/fsapi/p1_canary_test.go -> internal/mcp/mcp_test.go -> internal/fsapi/p1_canary_test.go`

## Communities (250 total, 45 thin omitted)

### Community 0 - "mind_data.go"
Cohesion: 0.20
Nodes (12): linkReq, rootsResp, TestNamedPaths(), namedPaths(), nextTarget(), breakPoint(), chunkText(), isSpaceByte() (+4 more)

### Community 1 - "main"
Cohesion: 0.03
Nodes (96): main(), a11y(), chat_ready(), close_extra_tabs(), cmd(), finder_route(), focus_list(), _icons_view() (+88 more)

### Community 2 - "API"
Cohesion: 0.03
Nodes (44): RedactWriter, 12.4 Engine lifecycle and diagnostics (1.2.0, AD-4; `lifecycle.go`, `internal/fsapi/lifecycle.go`, `internal/safego`, `internal/fsapi/diagnostics_status.go`), agentPackEntry, API, CloseHook, finderState, License, lifeState (+36 more)

### Community 3 - "net/http.Request"
Cohesion: 0.08
Nodes (34): allow(), decode(), decodeLimit(), fail(), withErrCode(), writeErr(), writeErrCode(), writeJSON() (+26 more)

### Community 4 - "bxNew"
Cohesion: 0.03
Nodes (111): brItem, bxActions, bxExit, bxFix, bxRun, bxSSE, parseExtList(), readActionHeader() (+103 more)

### Community 5 - "mind.js"
Cohesion: 0.06
Nodes (109): 20.9 Frontend as built (1.1, web UI), addToClaudeDesktop(), afterDataChange(), aiOf(), aiSettings(), applyBarFilter(), applyPull(), ask() (+101 more)

### Community 6 - "newFixture"
Cohesion: 0.03
Nodes (149): arcEnt, errResp, aiChatSpec(), TestAIAppleBridgeRoutes(), TestAISettingsRoute(), setBsdtarPath(), TestBsdtarBackedArchive(), tarSeed() (+141 more)

### Community 8 - "fsapi.Credentials"
Cohesion: 0.07
Nodes (29): 3. Security, authSetup, Credential, credInfo, GuardWith(), NewCredentials(), NewSecret(), RouteClass() (+21 more)

### Community 9 - "newFix"
Cohesion: 0.02
Nodes (160): TestLogListsSourceFoldersB09(), chatModelsWith(), TestChatSuggestionsGenericThenLearned(), TestEmptyResultExplanations(), TestFileNameTargeting(), TestOnDemandBoundedAndPrivacy(), TestOnDemandIndexOutsideWatchedFolders(), TestReclusterKeepsUserLinkedCluster() (+152 more)

### Community 10 - "AppDelegate"
Cohesion: 0.05
Nodes (5): AppDelegate, .appVersion, .logPath, stopEngineProcess(), Info

### Community 11 - "purgeSel"
Cohesion: 0.10
Nodes (15): diskPath(), foldEqual(), foldRunes(), isSymlink(), listedName(), listedNameIn(), listedPath(), mayBeWithin() (+7 more)

### Community 12 - "chat.js"
Cohesion: 0.08
Nodes (82): actionsEl(), agentsRows(), answerPlain(), ask(), attachLabelOf(), attachPaths(), attachScope(), attachSelection() (+74 more)

### Community 13 - "Proposal"
Cohesion: 0.04
Nodes (45): 19.13 Mind core as built (internal/mind, internal/fsapi/mind_api.go), 21.5 Proposal safety (internal/mind proposals, m_*.go), OpObserver, RegisterOpObserver(), containsStr(), plural(), cloneProposal(), decayWeight() (+37 more)

### Community 14 - ".runExtract"
Cohesion: 0.14
Nodes (16): JobCounts, jobUndo, placeCtx, placeResult, archiveBaseName(), reportText(), warningText(), isCancel() (+8 more)

### Community 15 - "context.Context"
Cohesion: 0.04
Nodes (42): Apple, AppleBridge, AppleRequest, AppleResult, autoOllama, ChatMsg, ChatRequest, ChatResponse (+34 more)

### Community 16 - "privacy_test.go"
Cohesion: 0.18
Nodes (31): TestPrivacyHardLinkDoesNotLeak(), NewPrivacy(), newPrivacy(), osFS(), BenchmarkPrivacyLevel5000(), fakePrivacy(), itoa(), LocalOrDefault() (+23 more)

### Community 17 - "String"
Cohesion: 0.10
Nodes (29): AppIntents, AddTagsWithStromIntent, CompressFilesWithStromIntent, CopyFilesWithStromIntent, ExtractArchiveWithStromIntent, FindFilesWithStromIntent, GetCurrentFolderInStromIntent, GetSelectedFilesInStromIntent (+21 more)

### Community 18 - "app.js"
Cohesion: 0.06
Nodes (54): ancestors(), api(), ApiError, applyThumb(), cancelAddress(), cfCard(), checkRestart(), closeInfo() (+46 more)

### Community 19 - "Entry"
Cohesion: 0.06
Nodes (39): branchEntry, Entry, entrySorter, FinderSavedSearch, infoResp, listResp, SmartFolder, smartMatcher (+31 more)

### Community 20 - "docs_screenshots.py"
Cohesion: 0.06
Nodes (18): make_home(), office(), pdf(), png(), sized(), text(), main(), notes_html() (+10 more)

### Community 21 - "mac-check.sh"
Cohesion: 0.07
Nodes (57): die(), say(), build-strom.sh script, bad(), ok(), check.sh script, skip(), step() (+49 more)

### Community 22 - "sortedKeys"
Cohesion: 0.05
Nodes (33): 21.1 Tooling (scripts), 21.3 Content gates (internal/platform, internal/mind), 21.8 Verification and what moved to 1.2.0, 21.9 Strom Mind data controls (internal/mind/o_datacontrols.go, o_backup.go, internal/fsapi/mind_data.go), 21. v1.1.3 — Safety release (review of 1.1.2), newLearnState(), sortedKeys(), excludeFromBackup() (+25 more)

### Community 23 - ".Chat"
Cohesion: 0.05
Nodes (52): 21.7 Window (web/static), Chat history, Shared shapes, chatBody, agentChatAnswer(), TestAgentChatAnswerShape(), chatPrompt(), chatPromptFor() (+44 more)

### Community 24 - "os.FileInfo"
Cohesion: 0.05
Nodes (41): brPlan, fileKeyOf(), linkInfo(), fileKeyOf(), linkInfo(), foldCaseStat(), TestMCPScopePackFolderByIdentity(), cloudOnlyPath() (+33 more)

### Community 25 - "go_pkg_strings"
Cohesion: 0.11
Nodes (14): exitErr, HTTPError, Runner, RejectedError, codedError, pickTree, treeFile, treePlace (+6 more)

### Community 26 - "Graph"
Cohesion: 0.07
Nodes (20): TestRootOffline(), rootOffline(), walkTarget(), aliasKey(), decaying(), edgeKey(), srcRank(), symmetric() (+12 more)

### Community 27 - "NativeExtractBridge"
Cohesion: 0.13
Nodes (10): 20.10 Native as built (macos/Sources/PDFText.swift, MainMenu.swift, Automation.swift, AppDelegate.swift), 1.2.0 — Trust (security and architecture; small Swift changes), StromServerInfo, .current, Collector, .isFinished, ExtractJob, NativeExtractBridge (+2 more)

### Community 28 - "main"
Cohesion: 0.17
Nodes (20): main(), archive(), close_tree(), clusters(), context_menu(), dual(), end_dual(), icons() (+12 more)

### Community 29 - "run"
Cohesion: 0.09
Nodes (46): actionsSub(), afterUndo(), cancelRename(), canPaste(), checkPasteboard(), commandList(), copyPathSub(), copyText() (+38 more)

### Community 30 - ".Settings"
Cohesion: 0.11
Nodes (18): Workspace, WorkspacePane, WorkspaceTab, wsResp, init(), normalizeSmart(), smartKindKnown(), validateSmartSetting() (+10 more)

### Community 31 - "Service"
Cohesion: 0.04
Nodes (47): AskQuery, AskVocabulary, ChatRequestSpec, Gardener, GardenRun, GardenSource, GardenSummary, Hardware (+39 more)

### Community 32 - "frame"
Cohesion: 0.17
Nodes (19): applyShape(), content(), depth(), flyBy(), frame(), inView(), L(), lim() (+11 more)

### Community 33 - "Strom user guide"
Cohesion: 0.09
Nodes (22): 10. Automation, 11. macOS integration, 12. Command line, 13. Settings, 14. Permissions and data, 15. Keyboard shortcuts, 16. Troubleshooting and known limitations, 1. The window (+14 more)

### Community 34 - "newRulesFix"
Cohesion: 0.08
Nodes (47): rulesFix, findResult(), TestFRuleCloudOnlyCompressExtract(), extractRule(), TestRulesExtractCancelled(), TestRulesExtractFreeSpace(), TestRulesExtractTotalLimit(), zipOfSize() (+39 more)

### Community 35 - "NativeChrome"
Cohesion: 0.08
Nodes (13): FlippedView, .isFlipped, NativeChrome, Glass, liquid, off, vibrancy, .hasGlassView (+5 more)

### Community 36 - "New"
Cohesion: 0.07
Nodes (18): Pin, pinsDoc, pinsResp, place, section, method(), New(), runBounded() (+10 more)

### Community 37 - "badRequest"
Cohesion: 0.04
Nodes (64): brLeftError, brResult, bxBR, ChangeHook, Extension, mindOps, actPathsFromText(), badRequest() (+56 more)

### Community 38 - "StromWebView"
Cohesion: 0.09
Nodes (5): 14. v0.5 — Native macOS app (Swift shell), 20.11 1.1.1 fixes (user reports: Examplecorp example question, drag & drop, "found nothing", Ollama chat), FileDragSource, StromWebView, .pendingDragPaths

### Community 39 - "extract_pdf.go"
Cohesion: 0.07
Nodes (56): allocated(), buildPDF(), cmapPDF(), lowerTextLimit(), onePagePDF(), pdfStream(), rawLen(), TestOfficeTextIsBounded() (+48 more)

### Community 40 - "testing.T"
Cohesion: 0.02
Nodes (140): mcpFixture, TestStopExternalNeverKillsByNameB11(), TestRedact(), gone(), script(), TestContextCancelKillsProcessGroup(), TestDetachedSurvivesContext(), TestOutputCap() (+132 more)

### Community 41 - ".serveMCPOnce"
Cohesion: 0.10
Nodes (21): 19.15 MCP as built (internal/mcp, internal/fsapi/mcp_filter.go), MCPPolicy, mcpScope, LoadPrivacyView(), TestChatMCPScope(), TestAgentAnswersCarryNoHiddenCounts(), init(), withMCPHeader() (+13 more)

### Community 42 - "within"
Cohesion: 0.04
Nodes (57): allDigits(), containsWord(), extensionTokens(), fileNameBoost(), hasExtension(), isWordByte(), levenshtein1(), namedFiles() (+49 more)

### Community 43 - "invalidate"
Cohesion: 0.14
Nodes (39): applyQuery(), branchBy(), classicList(), endMorph(), fileOnto(), fire(), forget(), invalidate() (+31 more)

### Community 44 - "newMindFix"
Cohesion: 0.05
Nodes (38): mindFix, sseFrame, streamingOllama, newChatFix(), newStreamingOllama(), readSSE(), TestChatCloudNeverGetsLocalPassages(), TestChatHistoryAndIndexRoutes() (+30 more)

### Community 45 - "Test"
Cohesion: 0.09
Nodes (9): crashTrash, fakePlatform, nonRestorable, nonTestPlatform, Options, refusingTrash, stuckTrash, Platform (+1 more)

### Community 46 - "io.Reader"
Cohesion: 0.17
Nodes (22): readCloser, readTagger, toolsCtxReader, attr(), docxXML(), drawingText(), extractDocx(), extractODF() (+14 more)

### Community 47 - "has"
Cohesion: 0.31
Nodes (13): fmtDate(), has(), hook(), maybe(), openHistory(), doUndo(), load(), paint() (+5 more)

### Community 48 - "mustSettings"
Cohesion: 0.06
Nodes (65): mindGarden, MindModels, collectOllama(), TestChatStreamOllamaNotRunning(), TestOllamaChatOptions(), TestOllamaStreamParserEdgeCases(), TestStreamFirstTokenAndIdleTimeouts(), streamLines() (+57 more)

### Community 49 - "AppleModelBridge"
Cohesion: 0.09
Nodes (13): 19.17 Native as built (v1.0, Swift shell), Foundation, FoundationModels, AppleJob, AppleModelBridge, AppleOnDeviceModel, BridgeError, .errorDescription (+5 more)

### Community 51 - "v08_test.go"
Cohesion: 0.05
Nodes (48): fixture, savedSearch, searchResp, tiffBO, tiffBuilder, tiffTag, UndoEntry, undoJournal (+40 more)

### Community 52 - "thumbGet"
Cohesion: 0.13
Nodes (21): textResp, TestMCPAgentsFollowRenamedOffFolder(), TestThumbAnswerIsNotStored(), downscale(), encodeThumb(), jpegOrientation(), newRowConverter(), orient() (+13 more)

### Community 53 - "LoadJSON"
Cohesion: 0.11
Nodes (41): 12.1 Settings — Apple HIG, writeFileAtomicMode(), writeStreamAtomic(), cleanTemps(), syncDir(), WriteAtomic(), writeAtomic(), WriteStreamAtomic() (+33 more)

### Community 54 - "open_chat"
Cohesion: 0.24
Nodes (16): ai_save(), ai_settings(), ask_chat(), last_turn(), new_chat(), open_chat(), t_chat_citation(), t_chat_cloud_skip() (+8 more)

### Community 55 - "watchHub"
Cohesion: 0.22
Nodes (4): watchHub, watchInternal, watchPage, watchTunables()

### Community 56 - "Service"
Cohesion: 0.11
Nodes (16): FavCandidate, FavDiag, Prefs, Service, Snapshot, candidateNames(), classifyErr(), diagStatus() (+8 more)

### Community 57 - "closeMenus"
Cohesion: 0.14
Nodes (24): applyIconSize(), applySettings(), closeMenu(), closeMenus(), closeSub(), fillMenu(), menuKeydown(), openMoreMenu() (+16 more)

### Community 58 - "go_pkg_errors"
Cohesion: 0.21
Nodes (11): ckResult, createReq, httpError, opResp, opResult, pickRoots, rulesMemoDoc, syncPlanReq (+3 more)

### Community 59 - "attach"
Cohesion: 0.12
Nodes (27): attach(), endDrag(), endSession(), gChange(), gStart(), idle(), loc(), measure() (+19 more)

### Community 60 - "actExec"
Cohesion: 0.10
Nodes (20): Action, actRun, Find(), actArgBytes(), actExec(), actInterpreter(), actLookPath(), actExisting() (+12 more)

### Community 61 - "main.go"
Cohesion: 0.10
Nodes (14): claudeResp, cmpReq, credKey, diagReq, DiagStore, Handshake, pathResp, setResp (+6 more)

### Community 62 - ".Allowed"
Cohesion: 0.06
Nodes (13): recModels, hash32(), LexicalVector(), tokenWeight(), errModels, fakeModels, flakyModels, holdEmbed (+5 more)

### Community 63 - "onPane"
Cohesion: 0.17
Nodes (28): activatePane(), applyDualLayout(), assignPaneIds(), closeTab(), collapseBreadcrumb(), loadTab(), makeTab(), newTab() (+20 more)

### Community 64 - "tools.js"
Cohesion: 0.10
Nodes (41): applyMask(), btn(), check(), commandGroup(), computeRename(), escapeRe(), fallbackToast(), field() (+33 more)

### Community 65 - "NewTest"
Cohesion: 0.06
Nodes (34): 21.4 Agent boundary (internal/fsapi/mcp_filter.go, mind_api.go, internal/mcp), 3. Unfinished parts: finish or remove, codeResp, mcpRoute, Guard(), doErr(), TestErrorCodes(), TestRoutesWithNoCaller() (+26 more)

### Community 66 - ".Entities"
Cohesion: 0.09
Nodes (19): max64(), entityID(), renamedLocked(), dateOf(), newProvenance(), trimEntity(), namePatternOf(), migrateSnapshot() (+11 more)

### Community 67 - "17. v0.8 — Shortcuts, native Quick Look, history, workspaces, smart folders, sync, disk map, metadata, accessibility"
Cohesion: 0.14
Nodes (14): 17.10 Tests, 17.11 Backend as built (v0.8), 17.13 Native as built (v0.8, Swift shell), 17.1 Shortcuts actions (App Intents) — implements §16.3, 17.2 Native Quick Look (native app), 17.3 Undo history panel, 17.4 Workspaces (named tab sets), 17.5 Smart folders (saved searches) (+6 more)

### Community 68 - "Updates"
Cohesion: 0.09
Nodes (5): experimental(), MainMenu, MenuCommand, Updates, Sparkle

### Community 69 - "onJobEvent"
Cohesion: 0.16
Nodes (21): cancelConflictJob(), closeConflict(), conflictKeydown(), etaText(), finalizeJob(), finalizeLater(), hideFinishedJobs(), jobControl() (+13 more)

### Community 70 - "fakeServer"
Cohesion: 0.09
Nodes (7): countingSource, fakeServer, recorded, afterReturnWriter, mcpRecorder, fakeEngine, tokenEngine

### Community 71 - "Mind"
Cohesion: 0.03
Nodes (27): mindState, init(), ForDir(), jaccard(), PassageExtractable(), backoff(), isModelFailure(), TestBackoff() (+19 more)

### Community 72 - "Command"
Cohesion: 0.07
Nodes (31): Spec, bsdtarReader, capReader, qlState, serveDetached(), buildEnv(), Command(), find() (+23 more)

### Community 73 - "job"
Cohesion: 0.14
Nodes (10): job, JobConflict, jobDecision, jobManager, jobReq, JobResult, jobStart, JobView (+2 more)

### Community 74 - "h"
Cohesion: 0.28
Nodes (27): copyText(), h(), icon(), openSettings(), checkbox(), copyable(), diagLines(), finderDefaultLabel() (+19 more)

### Community 75 - "smoke.py"
Cohesion: 0.08
Nodes (25): base_config(), free_port(), host_has_ollama(), kill_fakes(), kill_pid(), calls_of(), iapi(), instance() (+17 more)

### Community 76 - "displayName"
Cohesion: 0.14
Nodes (26): addPins(), buildNav(), currentPins(), displayName(), ejectVolume(), finderFavorites(), finderPref(), folderIcon() (+18 more)

### Community 77 - "treedata.js"
Cohesion: 0.14
Nodes (23): buildLayout(), byUse(), favorites(), fmtDate(), fold(), fullName(), generate(), hay() (+15 more)

### Community 78 - "tags.go"
Cohesion: 0.23
Nodes (20): Tag, tagsReq, tagsResp, FuzzBplist(), TestTagCodec(), cleanTags(), colorIndex(), colorName() (+12 more)

### Community 79 - "look.test.js"
Cohesion: 0.08
Nodes (11): assert, El, fs, INFO, page(), path, STATIC, test (+3 more)

### Community 80 - "Strom"
Cohesion: 0.14
Nodes (14): Contributing, Documentation, Experimental features, Features, Install, License, Privacy, Quick start (+6 more)

### Community 81 - "native.js"
Cohesion: 0.11
Nodes (12): call(), editable(), importFromiPhone(), key(), openWorkspace(), run(), sendAppearance(), sendLook() (+4 more)

### Community 82 - "MarshalBplist"
Cohesion: 0.11
Nodes (28): URLString, aliasBplist(), TestBplistAliasedObjectsAreBounded(), TestBplistHugeDictCountDoesNotPanic(), TestBplistSharedRefsStillParse(), encCount(), encInt(), encString() (+20 more)

### Community 83 - "newWatchTest"
Cohesion: 0.15
Nodes (15): watchTest, TestWatchInternalSubscription(), changedFor(), countType(), newWatchTest(), TestWatchActivity(), TestWatchCap(), TestWatchClose() (+7 more)

### Community 84 - "newCanaryFix"
Cohesion: 0.17
Nodes (24): canaryFix, p1Agent, p1Backend, p1Exchange, TestAgentProposeKeepsToItsShareOfTheInbox(), agentProposals(), renameHiddenEntity(), TestP1AgentCannotProbeEntityAliases() (+16 more)

### Community 85 - "time.Time"
Cohesion: 0.03
Nodes (57): LoadPolicy, parentEntry, PowerProbe, PowerState, staticPower, SystemPower, testClock, fakeRun (+49 more)

### Community 86 - "main"
Cohesion: 0.09
Nodes (28): privateConfigDir(), resolveConfigDir(), TestResolveConfigDir(), ExpandPath(), TestMain(), DefaultConfigDir(), SettingsDefaults(), StartFolder() (+20 more)

### Community 87 - "Privacy"
Cohesion: 0.12
Nodes (15): fileKey, folderID, FolderLevel, match, Privacy, privacyDoc, PrivacyInfo, privSnap (+7 more)

### Community 88 - "fwrite"
Cohesion: 0.13
Nodes (27): TestRestoreFromTrashRemovesTrashinfo(), pathPresent(), forceCrossDevice(), fread(), fwrite(), TestFCrossDeviceMoveExistingTargetSurvives(), TestFCrossDeviceMoveRaceKeepsForeignTarget(), TestFCrossDeviceMoveVerifiesAndKeepsMtime() (+19 more)

### Community 89 - "ref_node_assert"
Cohesion: 0.07
Nodes (16): assert, fs, page, path, sink(), test, { vectors }, vm (+8 more)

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
Cohesion: 0.04
Nodes (54): holdPDF, nativeBridge, NativeJob, NativeResult, charsetReader(), collapseSpace(), consume(), cp1252Rune() (+46 more)

### Community 95 - "openUsage"
Cohesion: 0.23
Nodes (22): fmtSize(), openUsage(), busy(), closeMenu(), fetchUsage(), graft(), index(), load() (+14 more)

### Community 96 - "openRules"
Cohesion: 0.22
Nodes (25): confirmDlg(), openRules(), actRow(), changed(), condRow(), confirmAllItems(), confirmDiscard(), ensureIphoneInbox() (+17 more)

### Community 97 - "Keychain"
Cohesion: 0.08
Nodes (15): FileKeys, Keychain, LogEntry, LogFilter, StdinRunner, TransLog, addCommand(), NewKeychain() (+7 more)

### Community 98 - "Read"
Cohesion: 0.11
Nodes (34): TestPrivateConfigPlainLaunchForwards(), TestShellModeHonoursStromConfig(), Path(), Read(), Remove(), TestWriteReadRemove(), e2eEnv(), startMCP() (+26 more)

### Community 99 - "New"
Cohesion: 0.10
Nodes (30): TestPrivacyFailClosedSurvivesRestart(), TestPrivacyFailsClosed(), TestPrivacyMissingFileUsesBackup(), TestPrivacyRecoversFromBackup(), TestPrivacyFailClosedSurvivesDeleteAll(), gzContains(), TestCloseSavesBeforeWaitingForABusyLoop(), TestReconcilePassagesDecidesOnTheRealFile() (+22 more)

### Community 100 - "main"
Cohesion: 0.17
Nodes (16): main(), api(), req(), t_choose(), t_first_start(), t_guard(), t_learned(), t_limits() (+8 more)

### Community 101 - "tree.js"
Cohesion: 0.07
Nodes (47): ago(), anchor(), bigIcon(), branchAt(), carryClaim(), fileById(), fillCard(), fillWhy() (+39 more)

### Community 102 - "Strom — Explorer-style file manager for macOS"
Cohesion: 0.10
Nodes (21): 11.1 System language (i18n), 11.2 Finder setup adoption, 11. v0.5 — "Feels like part of macOS": system language + Finder setup, 12.2 Security — Apple best practices, 12. Revised plan (supersedes parts of §10–§11), 13. Quality bar for this run: "App Store-level quality, distributed directly", 18. (dropped) Expected Files, 1. Goals (+13 more)

### Community 103 - "Report"
Cohesion: 0.28
Nodes (6): key(), Report(), shortName(), entry, Issue, registry

### Community 104 - "api"
Cohesion: 0.16
Nodes (27): api(), entryIcon(), lsGet(), lsSet(), openChecksum(), compute(), loadSumFiles(), parseHash() (+19 more)

### Community 105 - "Settings"
Cohesion: 0.09
Nodes (24): ChatSettings, GardenEntity, GardenerSettings, GardenProposal, LoadPolicySettings, MCPSettings, ModelOverrides, ProviderConfig (+16 more)

### Community 106 - "go_pkg_fmt"
Cohesion: 0.13
Nodes (19): ArchivedObject, Dict, MutableData, Set, UUIDBytes, RuleMatch, RulePlanEntry, ruleTestResp (+11 more)

### Community 107 - "Changelog"
Cohesion: 0.10
Nodes (21): 0.1.0, 0.2.0, 0.3.0 — "Commander", 0.4.0 — Polish & robustness, 0.5.0 — Native app, 0.6.0 — macOS integration, 0.7.0 — Automation, 0.8.0 — Shortcuts, Quick Look, history, workspaces, smart folders, sync, disk map (+13 more)

### Community 109 - "TestPanickingLoopIsRecoveredAndLogged"
Cohesion: 0.13
Nodes (20): itoa(), TestDiagnosticsStatus(), TestPanickingBackgroundLoopIsRecovered(), addLocked(), clip(), Degraded(), Errors(), handle() (+12 more)

### Community 110 - "ReadTags"
Cohesion: 0.16
Nodes (31): TestReadTagsRefusesOversizedAttribute(), TestReadWriteTags(), xattrDir(), ChangeTags(), nameBytes(), sharedNameBplist(), TestDecodeTagsOutputIsBoundedByInput(), TestTagsDoNotFollowSymlinks() (+23 more)

### Community 111 - "auth.test.js"
Cohesion: 0.13
Nodes (9): assert, fs, path, read(), runPage(), STATIC, store(), test (+1 more)

### Community 112 - "openDuplicates"
Cohesion: 0.42
Nodes (9): openDuplicates(), chosen(), loadMeta(), worker(), newestOf(), relLoc(), render(), scan() (+1 more)

### Community 113 - "treecam.js"
Cohesion: 0.22
Nodes (14): basis(), bring(), clamp(), clampState(), depthOf(), dot(), fly(), keepInView() (+6 more)

### Community 114 - "Server"
Cohesion: 0.18
Nodes (9): maskVector, maskVectorMeta, decodeParams(), errf(), validID(), inMsg, outMsg, rpcError (+1 more)

### Community 115 - "Node"
Cohesion: 0.05
Nodes (31): containsFold(), cloneEvidence(), cloneNode(), ctxRank(), nameOf(), round3(), typeRank(), originHost() (+23 more)

### Community 116 - "session"
Cohesion: 0.33
Nodes (3): resp, session, toolResult

### Community 117 - "ollama_launch_test.go"
Cohesion: 0.05
Nodes (47): fakeLauncher, fakeProc, noLauncher, ollamaAt, OllamaInstall, OllamaLauncher, ollamaManager, OllamaProcess (+39 more)

### Community 118 - "brJournal"
Cohesion: 0.13
Nodes (16): brJournal, brJournalHead, brStep, brWhere(), brFound(), brIsTemp(), brLeftMessage(), brNewState() (+8 more)

### Community 119 - "dirPoller"
Cohesion: 0.22
Nodes (6): dirPoller, fseventsBatch, fseventsWatcher, pollSig, dirSignature(), TestDirPollerSkipsBigDirs()

### Community 120 - "ChatStep"
Cohesion: 0.17
Nodes (8): ChatMessage, ChatModels, ChatStep, extractModels, fakeChat, gateModels, histModels, testModels

### Community 121 - "PullRegistry"
Cohesion: 0.28
Nodes (6): pull, PullRegistry, PullView, newPullRegistry(), pullErrMessage(), validPullName()

### Community 122 - "thumbs.test.js"
Cohesion: 0.07
Nodes (20): assert, fs, path, STATIC, test, app, assert, block (+12 more)

### Community 123 - "rename_mask.go"
Cohesion: 0.18
Nodes (21): maskEntry, MaskOptions, maskResult, MaskRow, compileFind(), computeMask(), jsCased(), jsCaseIgnorable() (+13 more)

### Community 124 - "undo.test.js"
Cohesion: 0.20
Nodes (8): APP, assert, cut(), fs, page(), path, test, vm

### Community 125 - "rulesEngine"
Cohesion: 0.06
Nodes (32): 16.4 Folder rules (backend engine + Tools UI), compiledRule, Rule, ruleBaseline, ruleChange, ruleCond, RuleCondition, RuleLogEntry (+24 more)

### Community 126 - "Settings"
Cohesion: 0.09
Nodes (18): defaultsError, defaultsStore, fileStore, settingKind, Settings, settingSpec, SettingsStore, checkUnknownValue() (+10 more)

### Community 127 - "StromNotifier"
Cohesion: 0.13
Nodes (4): StromNotificationDelegate, StromNotifier, .supported, UserNotifications

### Community 128 - "time.Duration"
Cohesion: 0.07
Nodes (25): Anthropic, httpBase, OpenAI, Options, TimeoutError, bxDup, dupFile, dupGroup (+17 more)

### Community 129 - "Building and releasing Strom"
Cohesion: 0.18
Nodes (11): Architecture, Build and install on a Mac, Build variants, Building and releasing Strom, Checks, Development server, Documentation screenshots, Publishing a release (+3 more)

### Community 130 - "4. API contract (JSON)"
Cohesion: 0.22
Nodes (9): 4. API contract (JSON), `/api/system`: apiVersion and capabilities, Endpoints, Entry object, Error codes, Platform layer, Process flags, fullDiskAccess() (+1 more)

### Community 131 - "passageStore"
Cohesion: 0.06
Nodes (27): purgeProbe, Implementation notes, deviations and tests, probeFile(), bm25Tokens(), NewBM25(), sortHits(), TestBM25(), TestChunkSegments() (+19 more)

### Community 132 - "Go"
Cohesion: 0.33
Nodes (11): editWatcher, watchBackend, newWatchBackend(), newEditWatcher(), newEditWatcher(), newWatchBackend(), newWatchBackend(), newDirPoller() (+3 more)

### Community 133 - "FakeOllama"
Cohesion: 0.11
Nodes (8): FakeOllama, walk(), _chunk(), do_GET(), do_POST(), _grounded(), _json(), serve()

### Community 134 - "parseTIFFExif"
Cohesion: 0.29
Nodes (8): exifInfo, tiffEntry, tiffReader, parseExifTime(), parseTIFFExif(), readJPEGExif(), readLocalMetaGated(), TestExifReader()

### Community 135 - "previewEntry"
Cohesion: 0.18
Nodes (18): appendMarked(), applyPreviewVisibility(), cloudAction(), markPassageIn(), openPassage(), passageTermsRe(), previewCurrent(), previewEntry() (+10 more)

### Community 136 - "createPage"
Cohesion: 0.28
Nodes (15): createPage(), applyInfo(), applySymbols(), clearInfo(), layout(), loadSymbols(), markFrame(), post() (+7 more)

### Community 137 - "build"
Cohesion: 0.31
Nodes (15): api(), btn(), build(), addRow(), addTyped(), chosen(), close(), onKey() (+7 more)

### Community 138 - "lint.test.js"
Cohesion: 0.14
Nodes (12): assert, codeOnly(), DIRS, findAll(), fs, lineOf(), pages, path (+4 more)

### Community 139 - "Pilot"
Cohesion: 0.10
Nodes (8): AVFoundation, Carbon.HIToolbox, Cocoa, Pilot, Quartz, UniformTypeIdentifiers, Vision, WebKit

### Community 140 - "instanceBackend"
Cohesion: 0.14
Nodes (17): newFakeEngine(), newTokenEngine(), passages(), TestBackendPOSTAfterEngineMoved(), TestBackendPOSTBrokenAfterSendNotRepeated(), TestBackendRestartOnSamePortWithNewToken(), TestBackendTokenRefusedNoOtherEngine(), idempotencyKey() (+9 more)

### Community 141 - "CopyControl"
Cohesion: 0.10
Nodes (23): ctlReader, ctlItem(), writeZip(), writeZipCtl(), quarantineOf(), TestCopyMovePreserveXattrs(), TestExtractPropagatesQuarantine(), TestIndexExcludedFromTimeMachine() (+15 more)

### Community 142 - "CopyTreeCtl"
Cohesion: 0.14
Nodes (24): 21.6 File operations (internal/fsapi, internal/platform, internal/finder), TestNoProcessStartOutsideExecx(), showBeside(), stageNew(), TestCrossDeviceMoveChecks(), binaryFallback(), RenameNoReplace(), TempSibling() (+16 more)

### Community 143 - "Dirs"
Cohesion: 0.29
Nodes (5): Dirs, Default(), Resolve(), TestResolve(), TestSystemEndpoint()

### Community 144 - "animTo"
Cohesion: 0.20
Nodes (16): animTo(), copyState(), findContent(), fit(), frameLeaf(), frameLeaves(), frameRelated(), frameTopic() (+8 more)

### Community 145 - "TrashResult"
Cohesion: 0.12
Nodes (12): finderLikePlatform, replaceResult, deviceOf(), finderCancelled(), volumeTrash(), finderTrash(), start(), startIn() (+4 more)

### Community 146 - "9. v0.3 — "Commander" release: what Finder users miss + Total Commander + automation"
Cohesion: 0.18
Nodes (11): 9.1 Feature set and rationale, 9.2 Archive virtual paths, 9.3 New endpoints (backend), 9.4 Actions (automation) format, 9.5 CLI / remote control, 9.6 UI contract additions (frontend), 9.7 Frontend module split and hook interface (v0.3), 9.8 As-built notes (v0.3 integration) (+3 more)

### Community 147 - "kaDecoder"
Cohesion: 0.24
Nodes (7): bmReader, BookmarkURL, kaDecoder, plistDate(), asUID(), formatUUID(), uidOf()

### Community 148 - "Write"
Cohesion: 0.14
Nodes (16): Client, Instance, Forward(), NewClient(), pidAlive(), fakeInstance(), TestForward(), TestForwardSkipsHeadless() (+8 more)

### Community 149 - "cmpItem"
Cohesion: 0.09
Nodes (25): bxCmp, cmpItem, cmpState, cmpTwin, fileKey, SyncItem, syncPair, syncPlanResp (+17 more)

### Community 150 - "ModelWarnings"
Cohesion: 0.33
Nodes (6): anthropicLifecycle, ModelWarning, anthropicStatus(), dateSuffix(), ModelWarnings(), TestModelWarnings()

### Community 151 - "fakeFS"
Cohesion: 0.14
Nodes (3): fakeFS, fakeInfo, fnode

### Community 152 - "Favorite"
Cohesion: 0.15
Nodes (20): rawFavorite, finderResp, fileURLPath(), classify(), classifyAll(), field(), folderHint(), Favorite (+12 more)

### Community 153 - "Strom — reimplementation plan after the 1.1.2 review"
Cohesion: 0.20
Nodes (10): 0. Status, 1.1.3 — Safety (no Swift change, so the Mac build cannot break), 1.3.0 — Native services and search by meaning, 1.4.0 — Connections, 1. Architecture decisions (AD), 2. Releases and work packages, 4. Extensions that fit the philosophy, 5. Owner decisions (+2 more)

### Community 154 - "StagingJournal"
Cohesion: 0.17
Nodes (14): renameIntoTrash(), isDir(), trashByRename(), IsStagingName(), OpenStagingJournal(), runCrashHelper(), TestCopyCrashLeavesNothingUnderFinalName(), TestStagedCopyFailureLeavesTheNameAlone() (+6 more)

### Community 155 - "Strom privacy statement"
Cohesion: 0.18
Nodes (11): Agents (MCP), Deleting everything, Diagnostics export, Experimental features: not in a normal build, Network, Strom Mind, Strom privacy statement, Tree (+3 more)

### Community 156 - ".step"
Cohesion: 0.07
Nodes (39): movePair, replacedItem, RuleAction, ruleExec, RuleResult, ruleRunResp, ruleUndoStep, tagEdit (+31 more)

### Community 157 - "sync_case_test.go"
Cohesion: 0.19
Nodes (18): aliasDir(), caseInsensitiveDir(), foldsCase(), selfCopyTree(), TestCopyIntoItselfThroughACaseVariant(), TestCopyIntoItselfThroughAnAlias(), TestIntoItselfKeepsWorkingForPlainPaths(), TestMoveIntoTheSameFolderThroughACaseVariantIsANoOp() (+10 more)

### Community 158 - "connectEvents"
Cohesion: 0.12
Nodes (18): 15.1 Clipboard and drag & drop with other apps (native app; browser mode keeps today's behaviour), 15.2 Live refresh (backend + frontend, both modes), 15.3 macOS integration, 15.4 Spotlight search, 15.5 Native bridge protocol (native.js ↔ Swift), 15.6 As built / review notes (v0.6.0), 15. v0.6 — "Part of macOS": clipboard & drag between apps, live refresh, system integration, Spotlight, connectEvents() (+10 more)

### Community 159 - "tools.go"
Cohesion: 0.12
Nodes (35): isMissingRoute(), isNotFound(), withIdempotencyKey(), TestHTTPBackendErrors(), resourceErr(), resourceURI(), allPaths(), asObject() (+27 more)

### Community 160 - "fatmerge/main.go"
Cohesion: 0.27
Nodes (5): bytesReaderAt, slice, main(), roundUp(), run()

### Community 161 - "archIndex"
Cohesion: 0.09
Nodes (18): archCache, archIndex, archNode, archRef, mtreeEntry, archVPath(), decodeCP437(), errTooManyEntries() (+10 more)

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

### Community 166 - "NewService"
Cohesion: 0.16
Nodes (18): FixtureItem, Options, Runner, BuildFavoritesSFL(), fixtureFavorites(), TestParseFavorites(), seedSFL(), NewService() (+10 more)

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

### Community 175 - "UID"
Cohesion: 0.22
Nodes (10): KeyedArchiver, UID, sortedKeys(), toAny(), xmlText(), xmlValue(), parsePlistXML(), plistNext() (+2 more)

### Community 176 - "metaData"
Cohesion: 0.19
Nodes (11): metaData, MetaItem, metaResp, parseMdlsPlist(), plistNum(), plistStr(), readLocalMeta(), expandRuleTokensEsc() (+3 more)

### Community 177 - "8. Strom Mind"
Cohesion: 0.29
Nodes (7): 8. Strom Mind, Forget a folder, delete Strom Mind data, Learned working folders, Meaning in the sidebar, Privacy per folder, Proposals inbox, Related and Why

### Community 180 - "nonTestAPI"
Cohesion: 0.26
Nodes (10): fakeCall, fakeRunner, appleScriptString(), nonTestAPI(), TestCloudEndpoint(), TestConnect(), TestEject(), TestPlacesEjectable() (+2 more)

### Community 181 - "run"
Cohesion: 0.31
Nodes (5): run(), ck(), finish(), step(), sleep()

### Community 183 - "platform/xattr_darwin.go"
Cohesion: 0.18
Nodes (7): bytePtr(), getXattrRaw(), listXattrRaw(), setXattrRaw(), listXattrRaw(), splitNames(), TestSplitNames()

### Community 185 - "mcp/schema.go"
Cohesion: 0.23
Nodes (12): TestSchemaValidate(), arr(), boolp(), enum(), integer(), intp(), nonEmpty(), num() (+4 more)

### Community 186 - "20. v1.1 — Chat with your files (grounded answers with sources)"
Cohesion: 0.13
Nodes (15): 20.1 Full-text extraction (internal/mind/extract*), 20.2 Passages and index, 20.3 Answering, 20.4 API, 20.5 UI, 20.6 Native, 20.7 Tests, 20.8 Backend as built (internal/mind extract*/passages*/bm25/retrieve/chat, internal/ai chat, internal/fsapi chat_api.go + native_api.go, internal/mcp) (+7 more)

### Community 187 - "refresh"
Cohesion: 0.12
Nodes (41): 19.16 Frontend as built (v1.0, web UI), addRecent(), afterMutation(), announce(), applyNav(), bindFilter(), closeResultView(), commitRename() (+33 more)

### Community 188 - ".parentOf"
Cohesion: 0.25
Nodes (8): extFamily(), sizeClose(), versionParts(), versionStem(), chooseKeep(), itoa64(), TestM_VersionStems(), dupMember

### Community 189 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope and design, Security policy, Supported versions

### Community 190 - "newBuildTree"
Cohesion: 0.22
Nodes (13): copyFile(), needBash(), newBuildTree(), pyQuote(), readOr(), releaseGate(), shQuote(), TestBuildLogStaysInDist() (+5 more)

### Community 191 - "runAction"
Cohesion: 0.30
Nodes (14): actionsFor(), applicable(), blockedReason(), confirmFor(), loadActions(), normEntry(), fill(), paletteSources() (+6 more)

### Community 192 - "run"
Cohesion: 0.18
Nodes (10): TestRulesConflictPolicies(), TestCompare(), execTimeout(), runTool(), TestFRunToolTimeout(), run(), fakeInstance(), realPath() (+2 more)

### Community 193 - "openConnect"
Cohesion: 0.47
Nodes (9): normalizeServerURL(), openConnect(), connect(), renderRecent(), showError(), recentServers(), rememberServer(), saveRecentServers() (+1 more)

### Community 194 - "openModal"
Cohesion: 0.21
Nodes (13): actionIcon(), closeModal(), highlight(), openAbout(), fill(), openModal(), openPalette(), execute() (+5 more)

### Community 195 - "NewSettings"
Cohesion: 0.16
Nodes (19): FinderNewWindowFunc, serverURLWithoutPassword(), validateRecentServersSetting(), TestSettingsDefaultsLoadSurvivesUnreadableCharacters(), TestSettingsRefuseTextAPlistCannotCarry(), NewSettings(), marshalPlistXML(), plistFragment() (+11 more)

### Community 196 - "loadPrivacyView"
Cohesion: 0.21
Nodes (10): fsOps, scopeCall, stallState, statCall, sameFiles(), TestPrivacyViewDamagedFile(), TestPrivacyViewDecidesByIdentity(), writeFile() (+2 more)

### Community 197 - "net/url.Values"
Cohesion: 0.24
Nodes (5): startSession(), NewServer(), Backend, fakeCall, fakeMind

### Community 198 - "main"
Cohesion: 0.32
Nodes (10): main(), close_tools(), remote(), reset(), t_forged_chat_drop(), t_held_delete(), t_held_return(), t_remote_reveal() (+2 more)

### Community 199 - "10. v0.4 — "Polish & robustness""
Cohesion: 0.33
Nodes (6): 10.1 Scope, 10.2 Jobs API (backend), 10.3 Thumbnails & Quick Look (backend), 10.4 Settings (backend), 10.5 UI contract additions, 10. v0.4 — "Polish & robustness"

### Community 200 - "Agents (MCP)"
Cohesion: 0.50
Nodes (4): Agents (MCP), Choose what agents can see, Set it up, What agents can do

### Community 208 - "bindPane"
Cohesion: 0.08
Nodes (41): applyColumnWidths(), ariaLabel(), bindPane(), computeFolderSizes(), emitSelection(), entryOf(), fetchVisibleTags(), filterFn() (+33 more)

### Community 209 - "setDropTarget"
Cohesion: 0.25
Nodes (15): canDropInto(), clearNativeDrag(), dragFolders(), drop(), dropTargetFrom(), end(), endDrag(), exit() (+7 more)

### Community 211 - "usage-check.sh"
Cohesion: 0.83
Nodes (3): n(), pct(), usage-check.sh script

### Community 217 - "paths.test.js"
Cohesion: 0.18
Nodes (8): assert, fs, page, path, sink(), STATIC, test, vm

### Community 219 - "jsNum"
Cohesion: 0.18
Nodes (8): jsNum, TestMaskEngineOutputIsBounded(), jsNumberString(), jn(), sp(), TestComputeMaskConflicts(), TestComputeMaskTable(), TestJSNumberString()

### Community 223 - "pad2"
Cohesion: 0.25
Nodes (11): maskCtx, formatDuration(), applyMask(), maskMetaToken(), maskMetaValue(), maskToken(), pad2(), substrSpec() (+3 more)

### Community 224 - "mergeClaudeConfig"
Cohesion: 0.20
Nodes (10): jsonMember, detectIndent(), insertMember(), lineDiff(), marshalIndented(), mergeClaudeConfig(), objectMembers(), splitLines() (+2 more)

### Community 225 - "p1Session"
Cohesion: 0.22
Nodes (6): p1Session, jsonStrings(), mustJSON(), TestReadLineLimits(), readLine(), readShellHandshake()

### Community 226 - "ruleItem"
Cohesion: 0.38
Nodes (3): ruleItem, ruleNumMatch(), ruleStrMatch()

### Community 230 - "connect.test.js"
Cohesion: 0.20
Nodes (9): assert, fs, page, path, saved, sink(), stored, test (+1 more)

### Community 231 - "runSearch"
Cohesion: 0.28
Nodes (9): 17.12 Frontend as built (v0.8, web UI), goBack(), goForward(), histGo(), listRequest(), runSearch(), searchIn(), searchParams() (+1 more)

### Community 233 - "mkicon.go"
Cohesion: 0.33
Nodes (5): main(), render(), roundRect(), shade(), rgba

### Community 234 - "appdirs.LogWriter"
Cohesion: 0.32
Nodes (3): TestLogWriterRotation(), OpenLog(), openLogger()

### Community 237 - "16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules"
Cohesion: 0.29
Nodes (7): 16.1 URL scheme `strom://` (native app; `CFBundleURLTypes`), 16.2 Finder Service "Open in Strom", 16.3 Shortcuts actions (App Intents), 16.5 Dock menu, global hotkey, Finder folder, 16.6 Actions improvements + server-side rename mask, 16.7 As built (v0.7.0), 16. v0.7 — Automation: Shortcuts, Finder Services, URL scheme, folder rules

### Community 239 - "rename_race_test.go"
Cohesion: 0.43
Nodes (6): raceRename(), TestBatchRenameNeverReplacesAConcurrentItem(), TestBatchRenameRollbackNeverReplacesAConcurrentItem(), TestExtractHereNeverReplacesAConcurrentItem(), TestRenameUndoCaseOnlyStillWorks(), TestRenameUndoNeverReplacesAConcurrentItem()

## Knowledge Gaps
- **32 isolated node(s):** `.appVersion`, `.logPath`, `.current`, `.pendingDragPaths`, `liquid` (+27 more)
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 921 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **45 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` connect `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native` to `Strom — Explorer-style file manager for macOS`, `.serveMCPOnce`, `Proposal`, `AppleModelBridge`, `refresh`, `Service`?**
  _High betweenness centrality (0.118) - this node is a cross-community bridge._
- **What connects `.appVersion`, `.logPath`, `.current` to the rest of the system?**
  _32 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `main` be split into smaller, more focused modules?**
  _Cohesion score 0.030335861321776816 - nodes in this community are weakly interconnected._
- **Why does `19.16 Frontend as built (v1.0, web UI)` connect `refresh` to `bindPane`, `19. v1.0 — Strom Mind: a self-evolving meaning layer, LLM-native`, `FakeOllama`, `runSearch`?**
  _High betweenness centrality (0.098) - this node is a cross-community bridge._
- **Should `API` be split into smaller, more focused modules?**
  _Cohesion score 0.03140434255894139 - nodes in this community are weakly interconnected._
- **Why does `FakeOllama` connect `FakeOllama` to `main`, `smoke.py`, `refresh`?**
  _High betweenness centrality (0.090) - this node is a cross-community bridge._
- **Should `net/http.Request` be split into smaller, more focused modules?**
  _Cohesion score 0.08169291338582677 - nodes in this community are weakly interconnected._