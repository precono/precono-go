#ifndef PRECONO_FFI_H
#define PRECONO_FFI_H

#ifdef __cplusplus
extern "C" {
#endif

/* C ABI for the Rust Precono core. Every function returns a heap-allocated
 * JSON envelope: {"ok":true,"result":...} or {"ok":false,"error":"..."}.
 * Release returned strings with precono_string_free. */
char *precono_schema_version(void);
char *precono_validate(const char *target, const char *input);
char *precono_validate_profile(const char *input);
char *precono_validate_with_registry(const char *target, const char *input,
                                     const char *profiles, unsigned char strict);
char *precono_canonical_json(const char *input);
char *precono_schema_document(const char *name);
char *precono_schema_targets(void);
char *precono_enum_values(const char *name);
void precono_string_free(char *ptr);

#ifdef __cplusplus
}
#endif

#endif
