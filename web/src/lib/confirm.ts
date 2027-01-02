// The type import also declares the file without styles, which confirm.css brings.
import type {} from "sweetalert2"
import Swal from "sweetalert2/dist/sweetalert2.js"
import { buttonClass } from "../components/ui/buttonStyles"
import "../styles/confirm.css"

interface Question {
  title: string
  /** What the action breaks. Leave it out when the title says everything. */
  text?: string
  /** The button that starts the action, such as "Delete the room". It is read as HTML, so put no name into it. */
  action: string
}

/** Asks before an action that deletes something. Returns true only after a click on the action. */
export async function confirmAction({ title, text, action }: Question): Promise<boolean> {
  // The browser's Back button opens another page, where the question makes no sense.
  const close = () => Swal.close()
  window.addEventListener("popstate", close)
  try {
    // "titleText" and "text" stay text, while "title" and "html" would run a name as HTML.
    const { isConfirmed } = await Swal.fire({
      titleText: title,
      text,
      showCancelButton: true,
      confirmButtonText: action,
      cancelButtonText: "Cancel",
      reverseButtons: true,
      focusCancel: true,
      buttonsStyling: false,
      customClass: {
        title: "!text-base !text-left",
        htmlContainer: "!text-sm !text-left !text-cyber-green-muted",
        actions: "gap-2",
        confirmButton: buttonClass("danger", "md"),
        cancelButton: buttonClass("outline", "md"),
      },
    })
    return isConfirmed
  } finally {
    window.removeEventListener("popstate", close)
  }
}
