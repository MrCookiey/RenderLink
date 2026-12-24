import Foundation
import AVFoundation

// Input is silent, upright, constant-rate Wan output. Resize to fill without stretching.
func export(_ asset: AVAsset, to path: String, composition: AVVideoComposition? = nil) throws {
    let preset = composition == nil ? AVAssetExportPresetPassthrough : AVAssetExportPresetHighestQuality
    guard let job = AVAssetExportSession(asset: asset, presetName: preset) else { throw Failure.export }
    job.outputURL = URL(fileURLWithPath: path)
    job.outputFileType = .mp4
    job.videoComposition = composition
    job.shouldOptimizeForNetworkUse = true
    let done = DispatchSemaphore(value: 0)
    job.exportAsynchronously { done.signal() }
    guard done.wait(timeout: .now() + 300) == .success, job.status == .completed else {
        job.cancelExport()
        throw Failure.export
    }
}
enum Failure: Error { case input, export }
func run(_ args: [String]) throws {
    guard args.count >= 4 else { throw Failure.input }
    if args[1] == "scale" {
        let asset = AVURLAsset(url: URL(fileURLWithPath: args[2]))
        guard let track = asset.tracks(withMediaType: .video).first else { throw Failure.input }
        let src = track.naturalSize
        guard src.width > 0, src.height > 0 else { throw Failure.input }
        let dst = src.width < src.height ? CGSize(width: 720, height: 1280) : CGSize(width: 1280, height: 720)
        let factor = max(dst.width/src.width, dst.height/src.height)
        let layer = AVMutableVideoCompositionLayerInstruction(assetTrack: track)
        layer.setTransform(CGAffineTransform(a: factor, b: 0, c: 0, d: factor,
            tx: (dst.width-src.width*factor)/2, ty: (dst.height-src.height*factor)/2), at: .zero)
        let instruction = AVMutableVideoCompositionInstruction()
        instruction.timeRange = CMTimeRange(start: .zero, duration: asset.duration)
        instruction.layerInstructions = [layer]
        let composition = AVMutableVideoComposition()
        composition.renderSize = dst
        composition.frameDuration = CMTime(value: 1, timescale: 16)
        composition.instructions = [instruction]
        try export(asset, to: args[3], composition: composition)
    } else if args[1] == "join" {
        let output = AVMutableComposition()
        guard let target = output.addMutableTrack(withMediaType: .video, preferredTrackID: kCMPersistentTrackID_Invalid) else { throw Failure.input }
        for file in args.dropFirst(3) {
            let asset = AVURLAsset(url: URL(fileURLWithPath: file))
            guard let track = asset.tracks(withMediaType: .video).first else { throw Failure.input }
            try target.insertTimeRange(track.timeRange, of: track, at: output.duration)
        }
        try export(output, to: args[2])
    } else { throw Failure.input }
}
do { try run(CommandLine.arguments) } catch { print(error); exit(1) }
