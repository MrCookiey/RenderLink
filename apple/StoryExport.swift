import Foundation
import AVFoundation
import CoreImage
#if canImport(FoundationModels)
import FoundationModels
#endif

// The optional prompt helper reads only scene text, never a reference photo.
if CommandLine.arguments.dropFirst().first == "enhance" {
    #if canImport(FoundationModels)
    if #available(macOS 26.0, *) {
        let text = String(decoding: FileHandle.standardInput.readDataToEndOfFile(), as: UTF8.self)
        Task.detached {
            guard case .available = SystemLanguageModel.default.availability else { exit(2) }
            do {
                let session = LanguageModelSession(instructions: "Rewrite the scene as one concise photographic image prompt under 90 words. Preserve exact names, model years, materials and colors. Describe realistic light and environment. Leave camera angles to the storyboard. Return only the prompt.")
                let response = try await session.respond(to: text)
                print(response.content)
                exit(0)
            } catch { exit(2) }
        }
        dispatchMain()
    }
    #endif
    exit(2)
}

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
        let quality = args.count > 4 ? args[4] : "draft"
        let grade = args.count > 5 ? args[5] : "natural"
        let short: CGFloat = quality == "ultra" ? 1080 : 720
        let long: CGFloat = quality == "ultra" ? 1920 : 1280
        let custom: Int32 = args.count > 6 ? (Int32(args[6]) ?? 0) : 0
        let compactFPS: Int32 = [8,12,16,24].contains(custom) ? custom : 24
        let fps: Int32 = quality == "ultra" ? 32 : quality == "compact" ? compactFPS : 16
        let dst = src.width < src.height ? CGSize(width: short, height: long) : CGSize(width: long, height: short)
        // Keep native clips intact whenever no transformation is needed.
        if src == dst && grade == "natural" {
            try FileManager.default.copyItem(atPath: args[2], toPath: args[3])
            return
        }
        if grade == "warm" || grade == "cool" {
            let bias: CGFloat = grade == "warm" ? 0.025 : -0.025
            let composition = AVMutableVideoComposition(asset: asset, applyingCIFiltersWithHandler: { request in
                let frame = request.sourceImage
                let scale = max(dst.width/frame.extent.width, dst.height/frame.extent.height)
                let centered = frame.transformed(by: CGAffineTransform(a: scale, b: 0, c: 0, d: scale,
                    tx: dst.width/2 - frame.extent.midX*scale, ty: dst.height/2 - frame.extent.midY*scale))
                let result = centered.applyingFilter("CIColorMatrix", parameters: [
                    "inputRVector": CIVector(x: 1+bias, y: 0, z: 0, w: 0),
                    "inputBVector": CIVector(x: 0, y: 0, z: 1-bias, w: 0)])
                request.finish(with: result.cropped(to: CGRect(origin: .zero, size: dst)), context: nil)
            })
            composition.renderSize = dst
            composition.frameDuration = CMTime(value: 1, timescale: fps)
            try export(asset, to: args[3], composition: composition)
            return
        }
        let factor = max(dst.width/src.width, dst.height/src.height)
        let layer = AVMutableVideoCompositionLayerInstruction(assetTrack: track)
        layer.setTransform(CGAffineTransform(a: factor, b: 0, c: 0, d: factor,
            tx: (dst.width-src.width*factor)/2, ty: (dst.height-src.height*factor)/2), at: .zero)
        let instruction = AVMutableVideoCompositionInstruction()
        instruction.timeRange = CMTimeRange(start: .zero, duration: asset.duration)
        instruction.layerInstructions = [layer]
        let composition = AVMutableVideoComposition()
        composition.renderSize = dst
        composition.frameDuration = CMTime(value: 1, timescale: fps)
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
