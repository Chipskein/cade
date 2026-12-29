// miniaudio.h is the copy llama.cpp vendors, already part of libmtmd. Both
// declare its functions static; the one symbol MA_API does not cover is
// renamed, or the link fails with two of them. Only the decoders and the
// converter are compiled: no sound device is ever opened.
#if defined(__GNUC__)
#pragma GCC diagnostic ignored "-Wunused-function"
#endif
#define MINIAUDIO_IMPLEMENTATION
#define MA_NO_ENCODING
#define MA_NO_DEVICE_IO
#define MA_NO_THREADING
#define MA_NO_RESOURCE_MANAGER
#define MA_NO_NODE_GRAPH
#define MA_NO_ENGINE
#define MA_NO_GENERATION
#define MA_API static
#define ma_atomic_global_lock cade_ma_atomic_global_lock
#include "miniaudio.h"

#include "cade_audio.h"

struct cade_audio_decoder { ma_decoder decoder; };
struct cade_audio_converter { ma_data_converter converter; };

static ma_encoding_format encoding_of(enum cade_audio_format format) {
	switch (format) {
		case CADE_AUDIO_WAV: return ma_encoding_format_wav;
		case CADE_AUDIO_FLAC: return ma_encoding_format_flac;
		case CADE_AUDIO_MP3: return ma_encoding_format_mp3;
	}
	return ma_encoding_format_unknown;
}

cade_audio_decoder * cade_audio_decoder_open(const void * data, size_t size, enum cade_audio_format format, uint32_t rate) {
	cade_audio_decoder * opened = calloc(1, sizeof(*opened));
	if (opened == NULL) {
		return NULL;
	}
	ma_decoder_config config = ma_decoder_config_init(ma_format_f32, 1, rate);
	config.encodingFormat = encoding_of(format);
	if (ma_decoder_init_memory(data, size, &config, &opened->decoder) != MA_SUCCESS) {
		free(opened);
		return NULL;
	}
	return opened;
}

int64_t cade_audio_decoder_read(cade_audio_decoder * decoder, float * out, uint64_t count) {
	ma_uint64 read = 0;
	ma_result result = ma_decoder_read_pcm_frames(&decoder->decoder, out, count, &read);
	if (result != MA_SUCCESS && result != MA_AT_END) {
		return -1;
	}
	return (int64_t)read;
}

void cade_audio_decoder_close(cade_audio_decoder * decoder) {
	ma_decoder_uninit(&decoder->decoder);
	free(decoder);
}

cade_audio_converter * cade_audio_converter_open(uint32_t channels, uint32_t rate_in, uint32_t rate_out) {
	cade_audio_converter * opened = calloc(1, sizeof(*opened));
	if (opened == NULL) {
		return NULL;
	}
	ma_data_converter_config config = ma_data_converter_config_init(ma_format_f32, ma_format_f32, channels, 1, rate_in, rate_out);
	if (ma_data_converter_init(&config, NULL, &opened->converter) != MA_SUCCESS) {
		free(opened);
		return NULL;
	}
	return opened;
}

int cade_audio_converter_process(cade_audio_converter * converter, const float * in, uint64_t frames, uint64_t * consumed,
                                 float * out, uint64_t capacity, uint64_t * produced) {
	ma_uint64 frames_in = frames;
	ma_uint64 frames_out = capacity;
	ma_result result = ma_data_converter_process_pcm_frames(&converter->converter, in, &frames_in, out, &frames_out);
	*consumed = frames_in;
	*produced = frames_out;
	return (int)result;
}

void cade_audio_converter_close(cade_audio_converter * converter) {
	ma_data_converter_uninit(&converter->converter, NULL);
	free(converter);
}
