import { useCallback, useEffect, useState } from "react"
import {
  assignFaceToPerson,
  createPerson,
  fetchPeople,
  fetchPersonSuggestions,
  mergePeople,
  renamePerson,
} from "@/api/endpoints"
import { findPersonNameConflict, nameConflictFromError } from "@/lib/person-name"
import { showToastError } from "@/lib/toast-utils"
import type { PersonNameConflictMode } from "@/components/people/PeopleDialogs"
import type { ImageFaceDTO, PersonDTO } from "@/types"
import type { ImagePerson } from "@/hooks/useImageFaces"
import type { LightboxMode } from "../lightbox/lightboxChrome"
import type { I18nContextValue } from "@/i18n/context"

export interface UseLightboxPeopleCatalogOptions {
  imagePath: string | null
  activeMode: LightboxMode
  /** Re-read the photo's faces after a catalog correction. */
  refreshFaces: () => void
  /** Host callback so a parent view can reload its people. */
  onPeopleChanged?: () => void
  /** Translation function, used for the failure toast. */
  t: I18nContextValue["t"]
}

export interface UseLightboxPeopleCatalogReturn {
  /** Full catalog, loaded when the People tab opens or the picker opens. */
  catalog: PersonDTO[]
  /** Named people only, loaded when the rename dialog opens. */
  suggestionCatalog: PersonDTO[]
  catalogBusy: boolean
  /** The face currently selected on the image stage, or null. */
  selectedFace: ImageFaceDTO | null
  assignPickerOpen: boolean
  createFromFaceOpen: boolean
  renameTarget: { personId: number; name: string } | null
  nameConflict: {
    pendingName: string
    conflict: PersonDTO
    mode: PersonNameConflictMode
  } | null
  openFaceActions: (face: ImageFaceDTO) => void
  closeFaceActions: () => void
  openAssignPicker: () => void
  handleAssignToPerson: (personId: number) => Promise<void>
  handleDetachFace: () => Promise<void>
  handleCreateFromFace: (name: string) => Promise<void>
  handleRenamePerson: (name: string) => Promise<void>
  handleNameConflictMerge: () => Promise<void>
  handleNameConflictChangeName: () => void
  handleNameConflictCancel: () => void
  /** Open the rename dialog for a person of the current photo. */
  startRename: (person: ImagePerson) => void
  /** Open the "create person from face" dialog. */
  setCreateFromFaceOpen: (open: boolean) => void
  /** Close the person picker dialog. */
  setAssignPickerOpen: (open: boolean) => void
  /** Close the rename dialog. */
  setRenameTarget: (target: { personId: number; name: string } | null) => void
  /** Discard all catalog state (per-image reset and close). */
  resetCatalog: () => void
}

/**
 * People catalog management for the lightbox: a selected face opens its
 * actions, and each action re-reads the photo so the boxes and the people list
 * stay in step. A taken name is never saved: the conflict dialog offers joining
 * the person that holds it or returning to the input.
 */
export function useLightboxPeopleCatalog({
  imagePath,
  activeMode,
  refreshFaces,
  onPeopleChanged,
  t,
}: UseLightboxPeopleCatalogOptions): UseLightboxPeopleCatalogReturn {
  // The selected face lives here; the orchestrator resolves the person label
  // from the faces list it already loads (see UnifiedLightbox).
  const [selectedFace, setSelectedFace] = useState<ImageFaceDTO | null>(null)
  const [assignPickerOpen, setAssignPickerOpen] = useState(false)
  const [createFromFaceOpen, setCreateFromFaceOpen] = useState(false)
  const [renameTarget, setRenameTarget] = useState<{ personId: number; name: string } | null>(null)
  const [catalog, setCatalog] = useState<PersonDTO[]>([])
  // Named people only, loaded when the rename dialog opens. It is far smaller
  // than the full catalog, so the suggestion chips appear without waiting for
  // the listing that counts photos for every person.
  const [suggestionCatalog, setSuggestionCatalog] = useState<PersonDTO[]>([])
  const [catalogBusy, setCatalogBusy] = useState(false)
  const [nameConflict, setNameConflict] = useState<{
    pendingName: string
    conflict: PersonDTO
    mode: PersonNameConflictMode
  } | null>(null)

  // The People tab loads the catalog so a typed name can be checked against
  // every person before any request; the server stays authoritative.
  useEffect(() => {
    if (activeMode !== "people") return
    let cancelled = false
    fetchPeople()
      .then((response) => {
        if (!cancelled) setCatalog(response.people ?? [])
      })
      .catch(() => {
        if (!cancelled) setCatalog([])
      })
    return () => {
      cancelled = true
    }
  }, [activeMode, imagePath])

  const openFaceActions = useCallback((face: ImageFaceDTO) => {
    setSelectedFace(face)
  }, [])

  const closeFaceActions = useCallback(() => {
    setSelectedFace(null)
    setAssignPickerOpen(false)
    setCreateFromFaceOpen(false)
  }, [])

  const openAssignPicker = useCallback(() => {
    setAssignPickerOpen(true)
    fetchPeople()
      .then((response) => setCatalog(response.people ?? []))
      .catch(() => setCatalog([]))
  }, [])

  const handleAssignToPerson = useCallback(
    async (personId: number) => {
      if (!selectedFace) return
      setCatalogBusy(true)
      try {
        await assignFaceToPerson(selectedFace.id, personId)
        closeFaceActions()
        refreshFaces()
        onPeopleChanged?.()
      } catch {
        showToastError(t("lightbox.people.actionFailed"))
      } finally {
        setCatalogBusy(false)
      }
    },
    [closeFaceActions, onPeopleChanged, refreshFaces, selectedFace, t],
  )

  const handleDetachFace = useCallback(async () => {
    if (!selectedFace) return
    setCatalogBusy(true)
    try {
      await assignFaceToPerson(selectedFace.id, 0)
      closeFaceActions()
      refreshFaces()
      onPeopleChanged?.()
    } catch {
      showToastError(t("lightbox.people.actionFailed"))
    } finally {
      setCatalogBusy(false)
    }
  }, [closeFaceActions, onPeopleChanged, refreshFaces, selectedFace, t])

  const handleCreateFromFace = useCallback(
    async (name: string) => {
      if (!selectedFace) return
      const conflict = findPersonNameConflict(name, catalog)
      if (conflict) {
        setNameConflict({ pendingName: name, conflict, mode: "attach-faces" })
        return
      }

      setCatalogBusy(true)
      try {
        await createPerson({
          ...(name.trim() ? { name: name.trim() } : {}),
          faceIds: [selectedFace.id],
        })
        closeFaceActions()
        refreshFaces()
        onPeopleChanged?.()
      } catch (err) {
        const holder = nameConflictFromError(err)
        if (holder) {
          setNameConflict({ pendingName: name, conflict: holder, mode: "attach-faces" })
          return
        }
        showToastError(t("lightbox.people.actionFailed"))
      } finally {
        setCatalogBusy(false)
      }
    },
    [catalog, closeFaceActions, onPeopleChanged, refreshFaces, selectedFace, t],
  )

  const handleRenamePerson = useCallback(
    async (name: string) => {
      if (!renameTarget) return
      const personId = renameTarget.personId

      const conflict = findPersonNameConflict(name, catalog, [personId])
      if (conflict) {
        // Keep the typed value so "choose another name" reopens the input with it.
        setRenameTarget({ personId, name })
        setNameConflict({ pendingName: name, conflict, mode: "merge-person" })
        return
      }

      setCatalogBusy(true)
      try {
        await renamePerson(personId, name)
        setRenameTarget(null)
        refreshFaces()
        onPeopleChanged?.()
      } catch (err) {
        const holder = nameConflictFromError(err)
        if (holder) {
          setRenameTarget({ personId, name })
          setNameConflict({ pendingName: name, conflict: holder, mode: "merge-person" })
          return
        }
        showToastError(t("lightbox.people.actionFailed"))
      } finally {
        setCatalogBusy(false)
      }
    },
    [catalog, onPeopleChanged, refreshFaces, renameTarget, t],
  )

  // The merge alternative of the conflict dialog: the cluster or the face joins
  // the person that already holds the name, and that person disappears as a
  // separate row.
  const handleNameConflictMerge = useCallback(async () => {
    const pending = nameConflict
    if (!pending) return

    setCatalogBusy(true)
    try {
      if (pending.mode === "attach-faces") {
        if (selectedFace) {
          await assignFaceToPerson(selectedFace.id, pending.conflict.id)
          closeFaceActions()
        }
      } else if (renameTarget) {
        await mergePeople({
          targetPersonId: pending.conflict.id,
          sourcePersonIds: [renameTarget.personId],
        })
        setRenameTarget(null)
      }
      setNameConflict(null)
      refreshFaces()
      onPeopleChanged?.()
    } catch {
      showToastError(t("lightbox.people.actionFailed"))
    } finally {
      setCatalogBusy(false)
    }
  }, [closeFaceActions, nameConflict, onPeopleChanged, refreshFaces, renameTarget, selectedFace, t])

  // "Choose another name": drop the conflict and let the user type again.
  const handleNameConflictChangeName = useCallback(() => {
    const pending = nameConflict
    if (!pending) return
    setNameConflict(null)
    if (pending.mode === "attach-faces") setCreateFromFaceOpen(true)
  }, [nameConflict])

  // Closing the conflict dialog abandons the whole attempt: nothing is saved.
  const handleNameConflictCancel = useCallback(() => {
    const pending = nameConflict
    setNameConflict(null)
    if (pending?.mode === "attach-faces") {
      setCreateFromFaceOpen(false)
      return
    }
    setRenameTarget(null)
  }, [nameConflict])

  // Open the rename dialog for a person of the current photo, loading the
  // suggestion catalog (named people only) while the dialog is open.
  const startRename = useCallback((person: ImagePerson) => {
    setRenameTarget({ personId: person.personId, name: person.name })
    fetchPersonSuggestions()
      .then((response) => setSuggestionCatalog(response.people ?? []))
      .catch(() => setSuggestionCatalog([]))
  }, [])

  // Discard all catalog state; called by the orchestrator's per-image reset
  // and by close.
  const resetCatalog = useCallback(() => {
    setSelectedFace(null)
    setAssignPickerOpen(false)
    setCreateFromFaceOpen(false)
    setRenameTarget(null)
    setNameConflict(null)
  }, [])

  return {
    catalog,
    suggestionCatalog,
    catalogBusy,
    selectedFace,
    assignPickerOpen,
    createFromFaceOpen,
    renameTarget,
    nameConflict,
    openFaceActions,
    closeFaceActions,
    openAssignPicker,
    handleAssignToPerson,
    handleDetachFace,
    handleCreateFromFace,
    handleRenamePerson,
    handleNameConflictMerge,
    handleNameConflictChangeName,
    handleNameConflictCancel,
    startRename,
    setCreateFromFaceOpen,
    setAssignPickerOpen,
    setRenameTarget,
    resetCatalog,
  }
}