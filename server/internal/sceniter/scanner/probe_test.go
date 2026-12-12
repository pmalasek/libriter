package scanner

import "testing"

func TestParseProbeDetails(t *testing.T) {
	p := parseProbe([]byte(`{"streams":[
	  {"index":0,"codec_type":"video","codec_name":"h264","width":720,"height":576,"pix_fmt":"yuv420p",
	   "sample_aspect_ratio":"64:45","color_transfer":"bt709","avg_frame_rate":"25/1","r_frame_rate":"50/1","field_order":"tt",
	   "side_data_list":[{"side_data_type":"Display Matrix","rotation":-90}]},
	  {"index":1,"codec_type":"audio","codec_name":"dts","profile":"DTS-HD MA","channels":6,"channel_layout":"5.1(side)",
	   "tags":{"language":"cze"},"disposition":{"default":1}},
	  {"index":2,"codec_type":"audio","codec_name":"ac3","channels":2,"disposition":{"comment":1}},
	  {"index":3,"codec_type":"audio","codec_name":"aac","channels":2,"disposition":{"visual_impaired":1}}
	],"format":{"format_name":"matroska,webm","duration":"60.0"}}`))
	if p.Error != "" {
		t.Fatal(p.Error)
	}
	if p.SampleAspect != "64:45" || p.ColorTransfer != "bt709" || p.FrameRate != "25/1" || p.Rotation != -90 ||
		p.FieldOrder != "tt" {
		t.Fatalf("obraz %+v", p)
	}
	dts := p.Streams[1]
	if dts.Profile == nil || *dts.Profile != "DTS-HD MA" || dts.ChannelLayout == nil || *dts.ChannelLayout != "5.1(side)" ||
		dts.IsComment || dts.IsVisualImpaired {
		t.Fatalf("DTS %+v", dts)
	}
	if !p.Streams[2].IsComment || !p.Streams[3].IsVisualImpaired {
		t.Fatalf("komentář / audiopopis %+v %+v", p.Streams[2], p.Streams[3])
	}

	// Neznámý poměr pixelů a otočení z tagu starších MP4.
	p = parseProbe([]byte(`{"streams":[{"index":0,"codec_type":"video","codec_name":"h264","sample_aspect_ratio":"0:1",
	  "r_frame_rate":"30000/1001","avg_frame_rate":"0/0","tags":{"rotate":"90"}}],"format":{"format_name":"mov,mp4"}}`))
	if p.SampleAspect != "" || p.Rotation != 90 || p.FrameRate != "30000/1001" {
		t.Fatalf("mp4 %+v", p)
	}
}
