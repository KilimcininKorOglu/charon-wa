import { useEffect, useRef } from "react"

/**
 * Gives the focus to an element when it appears, and gives it back to the earlier control
 * when it goes away. The element needs a tabIndex of -1.
 */
export function useTakenFocus<T extends HTMLElement>() {
  const element = useRef<T>(null)
  const opener = useRef<Element | null>(null)

  useEffect(() => {
    opener.current ??= document.activeElement
    element.current?.focus({ preventScroll: true })
    return () => {
      // The focus is nowhere after the removal of the element. Otherwise the user moved it.
      if (document.activeElement === document.body && opener.current instanceof HTMLElement) opener.current.focus()
    }
  }, [])

  return element
}
