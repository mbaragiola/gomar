import { nextTick, ref, useId } from 'vue'

// A form can report one actionable error at a time. Keep service failures
// separate, and preserve any permanent instructions while showing the error.
export function useFieldFeedback<Field extends string>() {
  const fieldForm = ref<HTMLFormElement>()
  const fieldId = useId()
  const fieldError = ref('')
  const invalid = ref<Field>()

  function fieldAttrs(field: Field | Field[], hint?: string) {
    const active = invalid.value !== undefined && (Array.isArray(field) ? field.includes(invalid.value) : field === invalid.value)
    return {
      'aria-invalid': active || undefined,
      'aria-describedby': active ? (hint ? `${fieldId} ${hint}` : fieldId) : hint,
    }
  }

  function clearField(...fields: Field[]) {
    if (fields.length && invalid.value && !fields.includes(invalid.value)) return
    invalid.value = undefined
    fieldError.value = ''
  }

  function rejectField(field: Field, message: string) {
    invalid.value = field
    fieldError.value = message || 'Revisá los datos ingresados.'
    void nextTick(() => {
      const form = fieldForm.value
      if (!form || (document.activeElement !== document.body && !form.contains(document.activeElement))) return
      form.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
    })
  }

  return { fieldForm, fieldId, fieldError, fieldAttrs, clearField, rejectField }
}
