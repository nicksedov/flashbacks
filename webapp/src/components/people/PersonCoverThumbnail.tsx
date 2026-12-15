import { useEffect, useState } from "react"
import type { PersonDTO } from "@/types"
import { fetchFaceThumbnail } from "@/api/endpoints"
import { LazyThumbnail } from "@/components/gallery/LazyThumbnail"

interface PersonCoverThumbnailProps {
  person: PersonDTO
  fallbackPath: string
}

/**
 * PersonCoverThumbnail renders a face-focused thumbnail for a person.
 *
 * When the person has a coverFaceId, it attempts to load the face thumbnail.
 * If the request fails or there's no coverFaceId, it falls back to the full-photo
 * thumbnail using LazyThumbnail.
 */
export function PersonCoverThumbnail({ person, fallbackPath }: PersonCoverThumbnailProps) {
  const [faceThumbnailUrl, setFaceThumbnailUrl] = useState<string | null>(null)

  useEffect(() => {
    if (!person.coverFaceId) {
      return
    }

    let cancelled = false

    fetchFaceThumbnail(person.coverFaceId)
      .then((response) => {
        if (!cancelled) {
          setFaceThumbnailUrl(response.thumbnail)
        }
      })
      .catch(() => {
        // On error, we'll fall back to the full-photo thumbnail
        if (!cancelled) {
          setFaceThumbnailUrl(null)
        }
      })

    return () => {
      cancelled = true
    }
  }, [person.coverFaceId])

  // If we have a face thumbnail, use it directly
  if (faceThumbnailUrl) {
    return (
      <img
        src={faceThumbnailUrl}
        alt={person.name || `Person ${person.id}`}
        className="h-full w-full object-cover"
      />
    )
  }

  // Fallback to full-photo thumbnail
  if (fallbackPath) {
    return <LazyThumbnail path={fallbackPath} fileName={person.name} loadingIcon="spinner" />
  }

  // No thumbnail available
  return null
}