#ifndef CADE_AUDIO_H
#define CADE_AUDIO_H

#include <stddef.h>
#include <stdint.h>

// The formats a decoder may be asked for. Naming one, instead of letting
// miniaudio try each, keeps a file that lies about its type from being read
// as another.
enum cade_audio_format { CADE_AUDIO_WAV = 0, CADE_AUDIO_FLAC = 1, CADE_AUDIO_MP3 = 2 };

typedef struct cade_audio_decoder cade_audio_decoder;
typedef struct cade_audio_converter cade_audio_converter;

// Decodes data, which must outlive the decoder, to mono float samples.
// Returns NULL when the data is not a readable file of the format.
cade_audio_decoder * cade_audio_decoder_open(const void * data, size_t size, enum cade_audio_format format, uint32_t rate);
// Returns how many samples were read, 0 at the end, or -1 on an error.
int64_t cade_audio_decoder_read(cade_audio_decoder * decoder, float * out, uint64_t count);
void cade_audio_decoder_close(cade_audio_decoder * decoder);

// Converts interleaved float frames to mono at another rate.
cade_audio_converter * cade_audio_converter_open(uint32_t channels, uint32_t rate_in, uint32_t rate_out);
// Sets *consumed and *produced; returns 0, or a miniaudio error.
int cade_audio_converter_process(cade_audio_converter * converter, const float * in, uint64_t frames, uint64_t * consumed,
                                 float * out, uint64_t capacity, uint64_t * produced);
void cade_audio_converter_close(cade_audio_converter * converter);

#endif
