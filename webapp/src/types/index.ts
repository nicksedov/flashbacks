export interface FileDTO {
  id: number
  path: string
  fileName: string
  dirPath: string
  modTime: string
}

export interface DuplicateGroupDTO {
  index: number
  hash: string
  size: number
  sizeHuman: string
  files: FileDTO[]
  thumbnail: string
  thumbnailCachePath?: string
}

export interface DuplicatesResponse {
  groups: DuplicateGroupDTO[]
  totalFiles: number
  pageFiles: number
  totalGroups: number
  scannedDirs: string[]
  currentPage: number
  pageSize: number
  totalPages: number
  hasPrevPage: boolean
  hasNextPage: boolean
  pageSizes: number[]
}

export interface ScanResponse {
  message: string
}

export interface FastScanResponse {
  message: string
  unchanged: number
  modified: number
  created: number
  deleted: number
  total: number
}

export type ScanPhase = "cleanup" | "scanning" | "complete"

export interface ScanStatusResponse {
  scanning: boolean
  /** Structured scan phase (localized in the UI); "" while idle. */
  phase: ScanPhase | ""
  progress: string
  currentDirectory: string
  totalFiles: number
  filesProcessed: number
  filesAdded: number
  filesDeleted: number
  filesUpdated: number
}

export interface ThumbnailResponse {
  thumbnail: string
}

export interface DeleteFilesRequest {
  filePaths: string[]
  trashDir: string
}

export interface DeleteFilesResponse {
  success: number
  failed: number
  failedFiles?: string[]
}

export interface FolderPattern {
  id: string
  folders: string[]
  duplicateCount: number
  totalFiles: number
}

export interface FolderPatternsResponse {
  patterns: FolderPattern[]
  singleFolderDuplicateCount: number
}

export interface BatchDeleteRule {
  patternId: string
  keepFolder: string
}

export interface BatchDeleteRequest {
  rules: BatchDeleteRule[]
  trashDir: string
}

export interface BatchDeleteResponse {
  rulesApplied: number
  filesDeleted: number
  failed: number
  failedFiles?: string[]
}

// --- Gallery Folder Types ---

export interface GalleryFolderDTO {
  id: number
  path: string
  fileCount: number
  createdAt: string
}

export interface GalleryFoldersResponse {
  folders: GalleryFolderDTO[]
  totalFolders: number
}

export interface AddFolderRequest {
  path: string
}

export interface AddFolderResponse {
  message: string
  folder: GalleryFolderDTO
  scanStarted: boolean
}

export interface RemoveFolderResponse {
  message: string
  filesRemoved: number
}

// --- Gallery Image Types ---

export interface GalleryImageDTO {
  id: number
  path: string
  fileName: string
  dirPath: string
  size: number
  sizeHuman: string
  modTime: string
  thumbnail?: string
  thumbnailCachePath?: string
  missingDate?: boolean
  missingGps?: boolean
}

export interface GalleryImagesResponse {
  images: GalleryImageDTO[]
  totalImages: number
  currentPage: number
  pageSize: number
  totalPages: number
  hasNextPage: boolean
}

// --- App Settings Types ---

export interface AppSettingsDTO {
  trashDir: string
  exifBackupDir: string
  thumbnailCachePath?: string
  thumbnailCacheSize?: number
  ocrConcurrentRequests?: number
  syncDays?: string
  dailySyncHour?: number
  dailySyncMinute?: number
  syncTimezoneOffset?: number
}

export interface UserSettingsDTO {
  theme: 
    | "light-purple" 
    | "dark-purple"
    | "light-green"
    | "dark-green"
    | "light-blue"
    | "dark-blue"
    | "light-orange"
    | "dark-orange"
    | "dark-contrast"
  language: "en" | "ru"
}

export interface UpdateSettingsRequest {
  trashDir?: string
  exifBackupDir?: string
  thumbnailCachePath?: string
  ocrConcurrentRequests?: number
  syncDays?: string
  dailySyncHour?: number
  dailySyncMinute?: number
  syncTimezoneOffset?: number
}

export interface SyncStatusResponse {
  running: boolean
  syncInProgress: boolean
  nextRunAt?: string | null
  lastSyncAt?: string | null
  lastSyncNew: number
  lastSyncUpdated: number
  lastSyncDeleted: number
  lastSyncThumbnails: number
  processedFiles: number
  totalFiles: number
}

export interface SyncHistoryEntry {
  id: number
  createdAt: string
  newFiles: number
  updatedFiles: number
  deletedFiles: number
  thumbnailsGenerated: number
}

export interface SyncHistoryResponse {
  entries: SyncHistoryEntry[]
  total: number
}

export interface UpdateUserSettingsRequest {
  theme?: "light-purple" | "dark-purple" | "light-green" | "dark-green" | "light-blue" | "dark-blue" | "light-orange" | "dark-orange" | "dark-contrast"
  language?: "en" | "ru"
}

// --- Trash Types ---

export interface TrashInfoResponse {
  fileCount: number
  totalSize: number
  totalSizeHuman: string
}

export interface CleanTrashResponse {
  deleted: number
  failed: number
}

export interface TrashItemDTO {
  id: number
  fileName: string
  trashPath: string
  originalPath: string
  size: number
  sizeHuman: string
  deletedAt: string
  thumbnail: string
}

export interface TrashDateGroup {
  date: string
  label: string
  itemCount: number
  items: TrashItemDTO[]
}

export interface TrashListResponse {
  groups: TrashDateGroup[]
  totalItems: number
  totalGroups: number
  hasMore: boolean
  nextCursor?: string | null
}

export interface RestoreTrashFileRequest {
  id: number
}

export interface DeleteTrashFileRequest {
  id: number
}

// --- Image Metadata Types ---

export interface ImageMetadataDTO {
  width: number
  height: number
  dimensions: string
  cameraModel: string
  lensModel: string
  iso: number
  aperture: string
  shutterSpeed: string
  focalLength: string
  dateTaken: string
  orientation: number
  colorSpace: string
  software: string
  gpsLatitude: number | null
  gpsLongitude: number | null
  nameLocal: string
  nameEng: string
  hasGps: boolean
  hasExif: boolean
}

export interface ImageMetadataResponse {
  found: boolean
  metadata?: ImageMetadataDTO
}

// --- Gallery Calendar Types ---

export interface CalendarDateGroup {
  date: string       // "YYYY-MM-DD"
  label: string      // Human-readable label
  imageCount: number
  images: GalleryImageDTO[]
}

export interface CalendarDateRange {
  minDate: string    // "YYYY-MM-DD" or empty
  maxDate: string    // "YYYY-MM-DD" or empty
  totalWithDate: number
  /** Calendar months (1-12) containing at least one image within the filter. */
  activeMonths?: number[]
  /** Years containing at least one image within the filter. */
  activeYears?: number[]
}

export interface CalendarMonthInfo {
  year: number
  month: number      // 1-12
  days: number[]     // Days that have images (1-31)
}

export interface TimelineDateMarker {
  date: string       // "YYYY-MM-DD"
  imageCount: number // Number of images on this date
  page: number       // Page number (1-based) where this date first appears (deprecated)
  cursor: string     // Cursor pointing to the start of this date
}

export interface CalendarAllDatesResponse {
  minDate: string    // "YYYY-MM-DD" or empty
  maxDate: string    // "YYYY-MM-DD" or empty
  dates: TimelineDateMarker[]
}

export interface CalendarSeekResponse {
  cursor: string     // Cursor pointing to the requested date
  actualDate: string // The actual date found (may differ if requested date has no images)
  imageCount: number // Number of images on this date
}

export interface GalleryCalendarResponse {
  groups: CalendarDateGroup[]
  totalImages: number
  totalGroups: number
  hasMore: boolean
  dateRange: CalendarDateRange
  months: CalendarMonthInfo[]
  nextCursor?: string  // Cursor-based pagination support
}

// --- Gallery Geolocation Types ---

export interface GeoClusterRequest {
  minLat: number
  maxLat: number
  minLng: number
  maxLng: number
  zoom: number
  width: number
  height: number
}

export interface GeoCluster {
  id: string
  latitude: number
  longitude: number
  count: number
}

export interface GeoClustersResponse {
  clusters: GeoCluster[]
  totalImages: number
}

export interface GeoImagesResponse {
  images: GalleryImageDTO[]
  totalImages: number
  currentPage: number
  pageSize: number
  totalPages: number
  hasNextPage: boolean
}

// --- Auth & User Types ---

export type UserRole = "admin" | "user"

// Approval lifecycle of a user account
export type AccountStatus = "active" | "pending" | "rejected"

// How user accounts are created (ACCOUNT_CREATION_MODE)
export type AccountCreationMode = "self_service" | "self_service_with_approval" | "admin_only"

export interface UserDTO {
  id: number
  login: string
  displayName: string
  role: UserRole
  accountStatus: AccountStatus
  hasAvatar: boolean
  isActive: boolean
  mustChangePassword: boolean
  statusChangedAt: string | null
  rejectionReason: string
  createdAt: string
  lastLoginAt: string | null
}

export interface AuthStatusResponse {
  isAuthenticated: boolean
  isBootstrapMode: boolean
  accountCreationMode: AccountCreationMode
  user?: UserDTO
}

export interface LoginRequest {
  login: string
  password: string
}

export interface LoginResponse {
  user?: UserDTO
  isBootstrap?: boolean
  message?: string
}

export interface RegisterRequest {
  login: string
  displayName: string
  password: string
}

export interface RegisterResponse {
  user?: UserDTO
  pending?: boolean
  message?: string
}

export interface ChangePasswordRequest {
  oldPassword: string
  newPassword: string
}

export interface BootstrapSetupRequest {
  newPassword: string
  displayName: string
}

export interface UpdateProfileRequest {
  displayName: string
}

export interface ChangePasswordResponse {
  message: string
  mustLogin?: boolean
}

export interface CreateUserRequest {
  login: string
  displayName: string
  role: UserRole
  password: string
}

export interface UpdateUserRequest {
  displayName?: string
  role?: UserRole
  isActive?: boolean
}

export interface ResetPasswordRequest {
  newPassword: string
}

export interface UsersListResponse {
  users: UserDTO[]
  total: number
}

export interface RejectUserRequest {
  reason: string
}

export interface ApproveUserResponse {
  user: UserDTO
  message: string
}

export interface RejectUserResponse {
  user: UserDTO
  message: string
}

// --- OCR Status Types ---

export interface OCRStatus {
  enabled: boolean
  health: string
  lastCheck?: string
  error?: string
  serviceUrl?: string
}

export interface OCRStatusResponse {
  status: OCRStatus
}

// --- EXIF Service Status Types ---

export interface ExifServiceStatus {
  enabled: boolean
  health: "healthy" | "unhealthy" | "disabled" | string
  lastCheck: string
  error: string
  serviceURL: string
}

// --- OCR Classification Types ---

export interface OcrBoundingBoxDTO {
  x: number
  y: number
  width: number
  height: number
  word: string
  confidence: number
}

export interface OcrDocumentDTO {
  id: number
  imageFileId: number
  path: string
  fileName: string
  dirPath: string
  size: number
  sizeHuman: string
  modTime: string
  thumbnail?: string
  thumbnailCachePath?: string
  meanConfidence: number
  weightedConfidence: number
  tokenCount: number
  angle: number
  scaleFactor: number
}

export interface OcrDocumentsResponse {
  documents: OcrDocumentDTO[]
  total: number
  currentPage: number
  pageSize: number
  totalPages: number
  hasNextPage: boolean
}

export interface OcrDataResponse {
  imagePath: string
  angle: number
  scaleFactor: number
  isTextDocument: boolean
  boundingBoxWidth: number
  boundingBoxHeight: number
  boxes: OcrBoundingBoxDTO[]
}

export interface OcrClassificationStatusResponse {
  processing: boolean
  incremental: boolean
  progress: string
  filesProcessed: number
  totalFiles: number
}

// --- LLM OCR Types ---

export type LlmProviderType = "ollama" | "ollama_cloud" | "openai" | "deepseek" | "alibaba"

// Instrument type for LLM instrument settings
export type LlmInstrumentType = "chat" | "vl" | "embedding" | "image_edit" | "ocr"

export interface LlmProviderDTO {
  id: number
  alias: string
  name: LlmProviderType
  apiUrl: string
  apiKey: string
  cachedModels: LlmModelDTO[] | null
}

// LlmInstrumentDTO represents an LLM instrument setting (one per type).
export interface LlmInstrumentDTO {
  type: LlmInstrumentType
  providerId: number
  model: string
  providerAlias: string
  providerName: string
}

// TagScanSettingsDTO represents tag scan schedule settings.
export interface TagScanSettingsDTO {
  enabled: boolean
  // days lists the weekdays tag scanning may run on as comma-separated numbers
  // (0=Sunday ... 6=Saturday); an empty string means the schedule is disabled.
  days: string
  startHour: number
  startMinute: number
  endHour: number
  endMinute: number
  timezoneOffset: number
}

// FaceRecognitionSettingsDTO represents face recognition schedule settings.
export interface FaceRecognitionSettingsDTO {
  enabled: boolean
  // days lists the weekdays face recognition may run on as comma-separated
  // numbers (0=Sunday ... 6=Saturday); an empty string means disabled.
  days: string
  startHour: number
  startMinute: number
  endHour: number
  endMinute: number
  timezoneOffset: number
}

// EmbeddingSettingsDTO represents embedding engine parameters.
export interface EmbeddingSettingsDTO {
  dimension: number
  batchSize: number
}

export interface LlmSettingsResponse {
  instruments: LlmInstrumentDTO[]
  tagScan: TagScanSettingsDTO
  faceRecognition: FaceRecognitionSettingsDTO
  embedding: EmbeddingSettingsDTO
  providers: LlmProviderDTO[]
}

export interface UpdateLlmSettingsRequest {
  // Instrument settings
  instrumentType?: LlmInstrumentType  // Which instrument to update
  instrumentModel?: string            // New model for the instrument
  providerId?: number                 // New provider ID for the instrument

  // Tag scan settings
  tagScanEnabled?: boolean
  tagScanDays?: string
  tagScanStartHour?: number
  tagScanStartMinute?: number
  tagScanEndHour?: number
  tagScanEndMinute?: number
  tagScanTimezoneOffset?: number

  // Face recognition settings
  faceRecognitionEnabled?: boolean
  faceRecognitionDays?: string
  faceRecognitionStartHour?: number
  faceRecognitionStartMinute?: number
  faceRecognitionEndHour?: number
  faceRecognitionEndMinute?: number
  faceRecognitionTimezoneOffset?: number

  // Embedding settings
  embeddingDimension?: number
  embeddingBatchSize?: number
}

// PersonDTO represents a discovered person in the People listing.
export interface PersonDTO {
  id: number
  name: string
  photoCount: number
  coverThumbnail: string
  coverFaceId?: number
}

export interface PeopleResponse {
  people: PersonDTO[]
}

export interface PersonPhotosResponse {
  images: GalleryImageDTO[]
  totalImages: number
  currentPage: number
  pageSize: number
  totalPages: number
  hasNextPage: boolean
}

export interface FaceStatusResponse {
  running: boolean
  processed: number
  total: number
  // windowOpen reports whether the current local time falls inside the job's
  // schedule window; false means the running loop waits for the next opening.
  windowOpen: boolean
  // nextRunAt is the next window opening on a selected weekday (RFC 3339);
  // absent when the job is stopped or its schedule selects no weekday.
  nextRunAt?: string
  // lastError is the last error the recognition job recorded.
  lastError?: string
}

// ImageFaceDTO is one face detected on a single image. The box values are pixels
// of the analysed image — the same frame /api/image serves — so the lightbox
// scales them by the rendered/natural size of the image it displays.
export interface ImageFaceDTO {
  id: number
  // personId is 0 for a face no person claims (clustering noise).
  personId: number
  // personName is empty while the person is unnamed.
  personName: string
  x: number
  y: number
  width: number
  height: number
  confidence: number
}

export interface ImageFacesResponse {
  faces: ImageFaceDTO[]
}

// UnassignedFaceDTO is one face that belongs to no person, together with the
// photo it was detected on. The box values are in the analysed image's frame.
export interface UnassignedFaceDTO {
  id: number
  // personId is always 0 in the unassigned listing.
  personId: number
  path: string
  fileName: string
  x: number
  y: number
  width: number
  height: number
  confidence: number
}

export interface UnassignedFacesResponse {
  faces: UnassignedFaceDTO[]
  totalFaces: number
  currentPage: number
  pageSize: number
  totalPages: number
  hasNextPage: boolean
}

// RenamePersonRequest sets a person's name; an empty name clears it.
export interface RenamePersonRequest {
  name: string
}

// CreatePersonRequest builds a person from unassigned faces.
export interface CreatePersonRequest {
  name?: string
  faceIds: number[]
}

// MergePeopleRequest folds source people into the target; an omitted name keeps
// the target's name.
export interface MergePeopleRequest {
  targetPersonId: number
  sourcePersonIds: number[]
  name?: string
}

// AssignFaceRequest moves a face to a person; 0 detaches it.
export interface AssignFaceRequest {
  personId: number
}

export interface TagScanStatusResponse {
  running: boolean
  paused: boolean
  enabled: boolean
  schedule: string
  // windowOpen reports whether the current local time falls inside a selected
  // weekday and the configured tagging window; false means the job is waiting.
  windowOpen: boolean
  // nextRunAt is the next window opening on a selected weekday (RFC 3339 in
  // the schedule's timezone); absent when tagging is disabled, selects no
  // weekday, or the scan loop is stopped.
  nextRunAt?: string
  scanned: number
  remaining: number
  total: number
  currentImage?: string
  lastError?: string
}

export interface LlmOcrRequest {
  imagePath: string
  force?: boolean
}

export interface LlmRecognizeStatusResponse {
  status: "processing" | "completed" | "failed" | "not_found"
  markdownContent?: string
  language?: string
  provider?: string
  model?: string
  processingTimeMs?: number
  error?: string
}

export interface LlmOcrDataResponse {
  found: boolean
  markdownContent?: string
  language?: string
  provider?: string
  model?: string
  processingTimeMs?: number
  success?: boolean
  error?: string
  createdAt?: string
}

export interface LlmModelDTO {
  id: string
  name: string
  size?: number
  contextLength?: number
  capabilities?: string[]
  inputModalities?: string[]
  outputModalities?: string[]
  inputPricePerMTok?: number
  outputPricePerMTok?: number
}

export interface LlmModelsResponse {
  success: boolean
  models: LlmModelDTO[]
  error?: string
  provider: string
  /** RFC3339 time of the last successful catalog refresh. */
  fetchedAt?: string
  /** True when the last refresh failed and the stored catalog was served. */
  stale?: boolean
  /** Failure text reported while `stale` is true. */
  refreshError?: string
}

// --- Thumbnail Cache Types ---

export interface ThumbnailCacheStatsResponse {
  totalSize: number
  totalFiles: number
  cacheDir: string
  enabled: boolean
  initialized: boolean
}

// --- AI Assistant Types ---

export type AiActionType = "describe" | "tags" | "recognizeText" | "askQuestion"

export interface AiActionRequest {
  imagePath: string
  action: AiActionType
  question?: string  // Only for "askQuestion" action
  language?: string  // UI language code (e.g. "en", "ru")
  force?: boolean    // Force regeneration, skip cached results
}

export interface AiActionStartResponse {
  taskId: string
  action: AiActionType
  status: string  // "processing"
}

export interface AiActionStatusResponse {
  taskId: string
  status: string  // "processing", "completed", "failed"
  action: AiActionType
  result?: string
  tags?: string[]  // Only for "tags" action
  error?: string
  provider?: string
  model?: string
  processingTimeMs?: number
}

// --- Geocode / GPS Types ---

export interface GeocodeSearchResult {
  lat: number
  lon: number
  displayName: string
  type: string
}

export interface GeocodeSearchResponse {
  results: GeocodeSearchResult[]
}

export interface UpdateGpsRequest {
  path: string
  lat: number
  lng: number
}

export interface UpdateGpsResponse {
  success: boolean
  lat: number
  lng: number
  nameLocal: string
  nameEng: string
}

export interface LocationCandidate {
  lat: number
  lng: number
  nameLocal: string
  nameEng: string
  photoCount: number
  thumbnail?: string
}

export interface LocationCandidatesResponse {
  candidates: LocationCandidate[]
}

export interface BatchUpdateGpsRequest {
  paths: string[]
  lat: number
  lng: number
}

export interface BatchUpdateGpsResponse {
  success: number
  failed: number
  skipped: number
  failedFiles?: string[]
  nameLocal: string
  nameEng: string
  lat: number
  lng: number
}

export interface BatchGpsJobRequest {
  paths: string[]
  lat: number
  lng: number
}

export interface BatchGpsJobAcceptedResponse {
  jobId: string
  total: number
}

export interface BatchGpsJobStatusResponse {
  status: "running" | "completed" | "cancelled"
  total: number
  processed: number
  success: number
  failed: number
  skipped: number
  nameLocal: string
  nameEng: string
  error?: string
}

// --- Chat / Agent Types ---

export interface Conversation {
  id: number
  imagePath?: string
  title: string
  summary?: string
  tokenCount: number
  maxTokens: number
  language: string
  createdAt: string
  updatedAt: string
}

export interface ChatMessage {
  id: number
  role: "user" | "assistant" | "system" | "tool"
  content: string
  toolCalls?: ChatToolCallInfo[]
  createdAt: string
}

export interface ChatToolCallInfo {
  /** Tool-call id; present in history responses merged by the server. */
  id?: string
  name: string
  arguments: string
  result: string
  /** Structured image paths of search-like tool results; used for thumbnails. */
  imagePaths?: string[]
}

export interface CreateConversationRequest {
  imagePath?: string
  language?: string
}

// SSE event types from the agent
export interface SSEToolCallEvent {
  type: "tool_call"
  name: string
  status: "running" | "completed"
}

export interface SSEToolResultEvent {
  type: "tool_result"
  name: string
  status: string
  result: string
  /** Structured image paths of search-like tool results. */
  imagePaths?: string[]
}

export interface SSEMessageEvent {
  type: "message"
  content: string
}

export interface SSEErrorEvent {
  type: "error"
  error: string
}

export interface SSEDoneEvent {
  type: "done"
}

export interface SSETokenUsageEvent {
	type: "token_usage"
	tokenCount: number
	maxTokens: number
	// DeepSeek-specific extended usage fields
	promptTokens?: number
	completionTokens?: number
	promptCacheHitTokens?: number
	promptCacheMissTokens?: number
	reasoningTokens?: number
}

export type SSEEvent = SSEToolCallEvent | SSEToolResultEvent | SSEMessageEvent | SSEErrorEvent | SSEDoneEvent | SSETokenUsageEvent

// --- Tag Search Types ---

// --- Smart Search Types ---

// --- Image Tags Types ---

export interface ImageTagsResponse {
  tags: string[]
}

// --- Smart Search Types ---

export interface SmartSearchResult {
  id: number
  path: string
  fileName: string
  modTime?: string
  similarity: number
  tags: string[]
  matchType?: "exact" | "embedding" | "both"
}

export interface SmartSearchResponse {
  images: SmartSearchResult[]
  total: number
  query: string
}

// --- Embedding Backfill Types ---

export interface EmbeddingBackfillStatus {
	running: boolean
	progress: {
		total: number
		processed: number
		remaining: number
		lastError: string
	}
}

// --- Move Files Types ---

export interface MoveFilesRequest {
	filePaths: string[]
	targetDir: string
}

export interface MoveFilesResponse {
	success: number
	failed: number
	failedFiles?: string[]
}

// --- Create Subfolder Types ---

export interface CreateFolderRequest {
	parentPath: string
	folderName: string
}

export interface CreateFolderResponse {
	message: string
	path: string
}

// --- Subdirectory Listing Types ---

export interface SubdirEntry {
	name: string
	path: string
}

export interface SubdirsResponse {
	subdirs: SubdirEntry[]
	path: string
}

// --- Enhancement Types ---

export interface EnhancementActionRequest {
	imagePath: string
}

export interface EnhancementActionResponse {
	success: boolean
	message: string
}
